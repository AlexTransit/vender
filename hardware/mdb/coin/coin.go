package coin

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/AlexTransit/vender/currency"
	"github.com/AlexTransit/vender/hardware/mdb"
	"github.com/AlexTransit/vender/hardware/money"
	"github.com/AlexTransit/vender/internal/engine"
	"github.com/AlexTransit/vender/internal/state"
	"github.com/temoto/alive/v2"
)

var CoinValidator *CoinAcceptor

const (
	TypeCount = 16
)

//go:generate stringer -type=CoinRouting -trimprefix=Routing
type CoinRouting uint8

const (
	RoutingCashBox CoinRouting = 0
	RoutingTubes   CoinRouting = 1
	RoutingNotUsed CoinRouting = 2
	RoutingReject  CoinRouting = 3
)

//go:generate stringer -type=Features -trimprefix=Feature
type Features uint32

const (
	FeatureAlternativePayout Features = 1 << iota
	FeatureExtendedDiagnostic
	FeatureControlledManualFillPayout
	FeatureFTL
)

type dispenseStrategy byte

const (
	maximumCountPriority dispenseStrategy = iota
	fullTubesPrioryty
	maximumAvailable
)

func (ds dispenseStrategy) String() string {
	switch ds {
	case maximumCountPriority:
		return "uniform level"
	case fullTubesPrioryty:
		return "full tubes priority"
	case maximumAvailable:
		return "minimal coins count"
	}
	return "unknow"
}

type CoinAcceptor struct { //nolint:maligned
	mdb.Device
	infoSetup          string
	infoIdentification string
	dispenseStrategy   dispenseStrategy
	pollmu             sync.Mutex // isolate active/idle polling
	max_coin           currency.Amount

	// parsed from SETUP
	supportedFeatures Features
	nominals          [TypeCount]currency.Nominal // final values, including all scaling factors
	typeRouting       uint16
	featureLevel      uint8
	scalingFactor     uint8

	// dynamic state useful for external code
	tubesmu sync.Mutex
	Tub     []Tube
	tubes   currency.NominalGroup
	padding [16]byte // добавлен padding для общей ширины структуры
}

type Tube struct {
	Nominal  currency.Nominal
	Count    uint
	TubeFull bool
}

const deviceName = "coin"

type CoinCommand byte

const (
	noCommand CoinCommand = iota
	Stop
)

var (
	ErrNoCredit      = errors.New("no Credit")
	ErrDoubleArrival = errors.New("double Arrival")
	ErrCoinRouting   = errors.New("coin Routing")
	ErrCoinJam       = errors.New("coin Jam")
	ErrSlugs         = errors.New("slugs")
)

func InitDevice(ctx context.Context) error {
	CoinValidator = new(CoinAcceptor)
	ca := CoinValidator
	g := state.GetGlobal(ctx)
	g.RegisterDevice(deviceName, ca, func() error {
		return ca.init(ctx)
	})
	return nil
}

func (ca *CoinAcceptor) init(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	mdbus, err := g.Mdb()
	if err != nil {
		return err
	}
	ca.Device.Init(mdbus, 0x08, "coin", binary.BigEndian)
	ca.max_coin = currency.Amount(g.Config.Money.MaximumCoin * g.Config.Money.Scale)
	ca.dispenseStrategy = dispenseStrategy(g.Config.Hardware.Mdb.Coin.DispenseStrategy)
	ca.scalingFactor = 1
	g.Engine.RegisterNewFunc(
		"coin.reset",
		func(ctx context.Context) error {
			return ca.CoinReset()
		},
	)
	g.Engine.RegisterNewFunc(
		"coin.status",
		func(ctx context.Context) error {
			ca.Log.Info(ca.TubeStatusString())
			return nil
		},
	)
	g.Engine.RegisterNewFunc(
		"coin.info", func(ctx context.Context) error {
			ca.Log.Infof(
				"%s\n%s\nDenomination - Quantity: %s",
				ca.infoIdentification,
				ca.infoSetup,
				ca.TubeStatusString(),
			)
			return nil
		},
	)

	g.Engine.Register("coin.dispence(?)",
		engine.FuncArg{Name: "coin.dispence", F: func(ctx context.Context, arg engine.Arg) (err error) {
			err = ca.Dispense(currency.Amount(arg.(int16)))
			return err
		}})
	err = ca.CoinReset()
	if err == nil {
		ca.Log.Infof("coin dispense strategy:%s tubes:%s", ca.dispenseStrategy.String(), ca.TubeStatusString())
	}
	return err
}

func (ca *CoinAcceptor) TubeStatusString() (coinCount []string) {
	// status = ca.dispenseStrategy.String()
	ca.ReadTubeStatus()
	sort.Slice(ca.Tub[:], func(i, j int) bool {
		return ca.Tub[i].Nominal < ca.Tub[j].Nominal
	})
	coinCount = make([]string, len(ca.Tub))
	for i, v := range ca.Tub {
		coinCount[i] = fmt.Sprintf("%s%s%d", v.Nominal.Format100I(), fullOrNo(v.TubeFull), v.Count)
	}
	return coinCount
}

func fullOrNo(tubefull bool) string {
	if tubefull {
		return "*"
	} else {
		return "-"
	}
}

// test dispense. dispence all nominals
func (ca *CoinAcceptor) TestingDispense() {
	for _, n := range ca.Tub {
		// fmt.Printf("\033[41m %v %v \033[0m\n", i, n.nominal)
		_, _ = ca.DispenceCoin(n.Nominal)
	}
}

func (ca *CoinAcceptor) ReturnMoney(amount currency.Amount) (err error) {
	strategy := ca.dispenseStrategy
	ca.dispenseStrategy = maximumAvailable
	err = ca.Dispense(amount)
	ca.dispenseStrategy = strategy
	return err
}

func (ca *CoinAcceptor) Dispense(amount currency.Amount) (err error) {
	if amount == 0 {
		return nil
	}
	ca.Log.Infof("dispence (%s) tubes (%v)", amount.Format100I(), ca.tubes.String())
	m := "dispensed coins: "
	dispenceAmount := amount
	for {
		var dispenseNominal currency.Nominal
		var e error
		switch {
		case ca.dispenseStrategy == maximumCountPriority:
			dispenseNominal, e = ca.nominalMaximumNumberOfCoins(dispenceAmount)
		case ca.dispenseStrategy == fullTubesPrioryty:
			dispenseNominal, e = ca.nominalWithFilledTube(dispenceAmount)
		default:
			dispenseNominal, e = ca.maximumAvailableNominal(dispenceAmount)
		}
		err = errors.Join(err, e)
		_, e = ca.DispenceCoin(dispenseNominal)
		m = m + dispenseNominal.Format100I() + " "
		err = errors.Join(err, e)
		if dispenceAmount <= currency.Amount(dispenseNominal) {
			break
		}
		dispenceAmount -= currency.Amount(dispenseNominal)
	}
	ca.Log.Infof("%s (%s)", m, ca.tubes.String())
	return err
}

func (ca *CoinAcceptor) nominalMaximumNumberOfCoins(notMore currency.Amount) (n currency.Nominal, err error) {
	sort.Slice(ca.Tub[:], func(i, j int) bool {
		if ca.Tub[i].Count == ca.Tub[j].Count {
			return ca.Tub[i].Nominal > ca.Tub[j].Nominal
		}
		return ca.Tub[i].Count > ca.Tub[j].Count
	})
	for _, v := range ca.Tub {
		if notMore >= currency.Amount(v.Nominal) {
			return v.Nominal, nil
		}
	}
	return ca.maximumAvailableNominal(notMore)
}

func (ca *CoinAcceptor) nominalWithFilledTube(notMore currency.Amount) (n currency.Nominal, err error) {
	for _, v := range ca.Tub {
		if notMore >= currency.Amount(v.Nominal) && v.TubeFull {
			return v.Nominal, nil
		}
	}
	return ca.maximumAvailableNominal(notMore)
}

func (ca *CoinAcceptor) maximumAvailableNominal(notMore currency.Amount) (n currency.Nominal, err error) {
	if len(ca.Tub) <= 1 {
		return 0, fmt.Errorf("no money to dispense (%s)", notMore.Format100I())
	}
	sort.Slice(ca.Tub[:], func(i, j int) bool {
		return ca.Tub[i].Nominal > ca.Tub[j].Nominal
	})
	for _, v := range ca.Tub {
		if notMore >= currency.Amount(v.Nominal) {
			return v.Nominal, nil
		}
	}
	n = ca.Tub[len(ca.Tub)-1].Nominal // get maximum avalible
	return n, fmt.Errorf("return bigged need:%s returned:%s", notMore.Format100I(), n.Format100I())
}

func (ca *CoinAcceptor) DispenceCoin(nominal currency.Nominal) (complete bool, err error) {
	if err = ca.ReadTubeStatus(); err != nil {
		return false, err
	}
	inTubeBefore := ca.tubes.InTube(nominal)
	if inTubeBefore == 0 {
		return false, fmt.Errorf("can`t dispense, tube value = 0")
	}
	coinType := ca.nominalCoinType(nominal)
	if coinType == -1 {
		return false, fmt.Errorf("can`t dispense, coin type not found")
	}
	request := mdb.MustPacketFromBytes([]byte{0x0d, (1 << 4) + uint8(coinType)}, true)
	if e := ca.Device.Tx(request, nil); e != nil {
		return false, fmt.Errorf("coin tx command. error:%v", e)
	}
	// timeout poll dispense 1 coin
	var errp error
	for range 50 {
		time.Sleep(500 * time.Millisecond)
		var emptyResponse bool
		emptyResponse, errp = ca.pollF(nil)
		err = errors.Join(err, errp)
		if emptyResponse {
			// stop poll
			if ert := ca.ReadTubeStatus(); ert != nil {
				err = errors.Join(err, ert)
				return false, err
			}
			InTubeNow := ca.tubes.InTube(nominal)
			if inTubeBefore-1 == ca.tubes.InTube(nominal) {
				return true, err
			}
			ee := fmt.Errorf("dispense one coin error. tube dismach nominal %v value before(%v) now(%v)", nominal.Format100I(), inTubeBefore, InTubeNow)
			ca.Log.Warning(ee)
			return false, ee
		}
	}
	return false, fmt.Errorf("coin dispense poll timeout t tube statuserror:%v", err)
}

func (ca *CoinAcceptor) CoinRun(alive *alive.Alive, returnEvent func(money.ValidatorEvent)) {
	ca.EnableAccept(ca.max_coin)
	refreshTime := time.Duration(200 * time.Millisecond)
	refreshTimer := time.NewTimer(refreshTime)
	ca.pollmu.Lock()
	stopRun := alive.StopChan()
	defer func() {
		refreshTimer.Stop()
		ca.DisableAccept()
		ca.pollmu.Unlock()
		alive.Done()
	}()
	again := true
	for again {
		select {
		case <-stopRun:
			again = false
		case <-refreshTimer.C:
			_, _ = ca.pollF(returnEvent)
			refreshTimer.Reset(refreshTime)
		}
	}
}

func (ca *CoinAcceptor) CoinReset() (err error) {
	ca.pollmu.Lock()
	defer ca.pollmu.Unlock()
	if err = ca.Device.Tx(ca.Device.PacketReset, nil); err != nil {
		return err
	}
	time.Sleep(200 * time.Millisecond)
	e := money.ValidatorEvent{}
	_, e.Err = ca.pollF(nil)
	time.Sleep(200 * time.Millisecond)
	_, e.Err = ca.pollF(nil)
	// if recive "changer was Reset" then read setup and status
	if e.Err != nil {
		return e.Err
	}
	return ca.readSetupAndStatus()
}

func (ca *CoinAcceptor) readSetupAndStatus() (err error) {
	if err = ca.setup(); err != nil {
		return err
	}
	if err = ca.CommandExpansionIdentification(); err != nil {
		return err
	}
	if err = ca.CommandFeatureEnable(FeatureExtendedDiagnostic); err != nil {
		return err
	}
	diagResult := new(DiagResult)
	if err = ca.ExpansionDiagStatus(diagResult); err != nil {
		return err
	}
	if !diagResult.OK() {
		ca.TeleError(errors.New("coin reset error:" + diagResult.Error()))
	}
	if err = ca.ReadTubeStatus(); err != nil {
		return err
	}
	return nil
}

func (ca *CoinAcceptor) pollF(returnEvent func(money.ValidatorEvent)) (empty bool, err error) {
	var response mdb.Packet
	if err := ca.Device.Tx(ca.Device.PacketPoll, &response); err != nil {
		ca.Log.WarningF("coin poll TX error:%v", err)
		return true, nil
	}
	rb := response.Bytes()
	bytesResponse := len(rb)
	if bytesResponse == 0 {
		return true, nil
	}
	for i := 0; i < bytesResponse; i++ {
		var e money.ValidatorEvent
		if rb[i]>>6 > 0 && i+1 < bytesResponse {
			e = ca.decodeByte(rb[i], rb[i+1])
			i++
		} else {
			e = ca.decodeByte(rb[i])
		}
		if returnEvent != nil && e.Event != money.NoEvent {
			returnEvent(e)
		}
		err = errors.Join(err, e.Err)
	}
	return false, err
}

func (ca *CoinAcceptor) decodeByte(b byte, b2 ...byte) (ve money.ValidatorEvent) {
	switch b {
	case 0x01: // Escrow request
		return money.ValidatorEvent{Event: money.CoinRejectKey}
	case 0x02: // Changer Payout Busy
	case 0x03: // No Credit
		return money.ValidatorEvent{Err: fmt.Errorf("coin. no credit. coin valid and not arrived")}
	case 0x04: // Defective Tube Sensor
		return money.ValidatorEvent{Err: fmt.Errorf("coin defective tube sensor")}
	case 0x05: // Double Arrival
		ca.Log.Warning("coin double arrival")
	// 	return money.PollItem{Status: money.StatusInfo, Error: ErrDoubleArrival}
	case 0x06: // Acceptor Unplugged
		return money.ValidatorEvent{Err: fmt.Errorf("coin acceptor unplugged")}
	case 0x07: // Tube Jam
		return money.ValidatorEvent{Err: fmt.Errorf("tube jam")}
	case 0x08: // ROM checksum error
		return money.ValidatorEvent{Err: fmt.Errorf("ROM checksum error")}
	case 0x09: // Coin Routing Error
		return money.ValidatorEvent{Err: fmt.Errorf("coin Routing Error")}
	case 0x0a: // Changer Busy
	case 0x0b: // Changer was Reset
		// if err := ca.readSetupAndStatus(); err != nil {
		// 	return money.ValidatorEvent{Err: fmt.Errorf("coin read setupConfig Error (%v)", err)}
		// }
		ca.Log.Info("coin reset complete")
	case 0x0c: // Coin Jam
		return money.ValidatorEvent{Err: fmt.Errorf("coin jam")}
	case 0x0d: // Possible Credited Coin Removal
		return money.ValidatorEvent{Err: fmt.Errorf("possible Credited Coin Removal")}
	}

	if b>>5 == 1 { // Slug count 001xxxxx
		slugs := b & 0x1f
		ca.Log.WarningF("slug count(%v)", slugs)
	}
	if b>>6 == 1 { // Coins Deposited
		// 	// b=01yyxxxx b2=number of coins in tube
		// 	// yy = coin routing
		// 	// xxxx = coin type
		coinType := b & 0xf
		routing := CoinRouting((b >> 4) & 3)
		ve.Nominal = ca.coinTypeNominal(coinType)
		ve.Event = money.Stacked
		// 	pi := money.PollItem{
		// 		DataNominal: ca.coinTypeNominal(coinType),
		// 		DataCount:   1,
		// 	}
		m := fmt.Sprintf("coin (%s) ", ve.Nominal.Format100I())
		switch routing {
		case RoutingCashBox:
			ve.Event = money.CoinCredit
			m = m + "income to cashbox"
		case RoutingTubes:
			ve.Event = money.CoinCredit
			ca.tubes.Add(ve.Nominal)
			m = m + "income to tube"
		case RoutingNotUsed:
			ve.Event = money.NoEvent
			m = m + " !!! routingNotUsed HZ what it"
		case RoutingReject:
			ve.Event = money.NoEvent
			m = m + " !!! reject"
		default:
			fmt.Printf("\033[41m panic \033[0m\n")
		}
		ca.Log.Info(m)
	}
	if b&0x80 != 0 { // Coins Dispensed Manually
		// b=1yyyxxxx b2=number of coins in tube
		// yyy = coins dispensed
		// xxxx = coin type
		count := (b >> 4) & 7
		nominal := ca.coinTypeNominal(b & 0xf).Format100I()
		ca.Log.Warning(fmt.Sprintf("manual dispense nominal(%s) count(%v) tubevoint(%v)", nominal, count, b2))
		return money.ValidatorEvent{}
	}

	// err := oerr.Errorf("parsePollItem unknown=%x", b)
	return ve
}

func (ca *CoinAcceptor) setup() error {
	const tag = deviceName + ".setup"
	const expectLengthMin = 7
	if err := ca.Device.TxReadSetup(); err != nil {
		return err
	}
	bs := ca.Device.SetupResponse.Bytes()
	if len(bs) < expectLengthMin {
		return errors.New("coin setup response small" + fmt.Sprintf("%v", bs))
	}
	ca.featureLevel = bs[0]
	ca.scalingFactor = bs[3]
	ca.typeRouting = ca.Device.ByteOrder.Uint16(bs[5 : 5+2])
	for i, sf := range bs[7 : 7+TypeCount] {
		if sf == 0 {
			continue
		}
		n := currency.Nominal(sf) * currency.Nominal(ca.scalingFactor)
		ca.Device.Log.Debugf("coin [%d] sf=%d nominal=(%d)%s",
			i, sf, n, currency.Amount(n).Format100I())
		ca.nominals[i] = n
	}
	ca.tubes.SetValid(ca.nominals[:])

	ca.infoSetup = fmt.Sprintf(
		"Changer Feature Level: %d\n"+
			"Country / Currency Code: %x\n"+
			"Coin Scaling Factor: %d\n"+
			"Decimal Places: %d\n"+
			"Coin Type Routing: %b\n"+
			"Coin Type Credit: %v",
		ca.featureLevel,
		bs[1:1+2],
		ca.scalingFactor,
		bs[4],
		ca.typeRouting,
		ca.nominals,
	)
	return nil
}

func (ca *CoinAcceptor) CommandExpansionIdentification() error {
	const tag = deviceName + ".ExpId"
	const expectLength = 33
	request := mdb.MustPacketFromHex("0f00", true)
	response := mdb.Packet{}
	err := ca.Device.Tx(request, &response)
	if err != nil {
		return errors.New(tag + err.Error())
	}
	ca.Device.Log.Debugf("%s response=(%d)%s", tag, response.Len(), response.Format())
	bs := response.Bytes()
	if len(bs) < expectLength {
		return errors.New("coin command get ExpansionIdentification return: " + response.Format())
	}
	ca.supportedFeatures = Features(ca.Device.ByteOrder.Uint32(bs[29 : 29+4]))
	ca.infoIdentification = fmt.Sprintf(
		"Manufacturer Code: '%s'\n"+
			"Serial Number: '%s'\n"+
			"Model Revision: '%s'\n"+
			"Software Version: %x\n"+
			"Optional Features: %b",
		bs[0:0+3],
		string(bs[3:3+12]),
		string(bs[15:15+12]),
		bs[27:27+2],
		ca.supportedFeatures,
	)
	return nil
}

func (ca *CoinAcceptor) CommandFeatureEnable(requested Features) error {
	const tag = deviceName + ".FeatureEnable"
	f := requested & ca.supportedFeatures
	buf := [6]byte{0x0f, 0x01}
	ca.Device.ByteOrder.PutUint32(buf[2:], uint32(f))
	request := mdb.MustPacketFromBytes(buf[:], true)
	if err := ca.Device.Tx(request, nil); err != nil {
		return errors.New(tag + err.Error())
	}
	return nil
}

func (ca *CoinAcceptor) ReadTubeStatus() error {
	const tag = deviceName + ".tubestatus"
	const expectLengthMin = 2
	request := mdb.MustPacketFromHex("0a", true)
	response := mdb.Packet{}
	if err := ca.Device.Tx(request, &response); err != nil {
		return err
	}
	bs := response.Bytes()
	if len(bs) < expectLengthMin {
		return errors.New("tube status response small. response: " + response.String())
	}
	fulls := ca.Device.ByteOrder.Uint16(bs[0:2])
	counts := bs[2:18]
	ca.tubesmu.Lock()
	defer ca.tubesmu.Unlock()
	ca.tubes.Clear()
	ca.Tub = make([]Tube, 0)
	ct := make(map[uint32]bool)
	for coinType := range uint8(TypeCount) {
		full := (fulls & (1 << coinType)) != 0
		nominal := ca.coinTypeNominal(coinType)
		if counts[coinType] != 0 {
			ct[uint32(nominal)] = full
		}
		if counts[coinType] != 0 {
			if err := ca.tubes.AddMany(nominal, uint(counts[coinType])); err != nil {
				return err
			}
		}
	}
	for k, v := range ct {
		ca.Tub = append(
			ca.Tub,
			Tube{
				Count:    ca.tubes.InTube(currency.Nominal(k)),
				Nominal:  currency.Nominal(k),
				TubeFull: v,
			},
		)
	}
	ca.Device.Log.Debugf("%s tubes=%s", tag, ca.tubes.String())
	return nil
}

func (ca *CoinAcceptor) coinTypeNominal(b byte) currency.Nominal {
	if b >= TypeCount {
		ca.Device.Log.Errorf("invalid coin type: %d", b)
		return 0
	}
	return ca.nominals[b]
}

func (ca *CoinAcceptor) ExpansionDiagStatus(result *DiagResult) error {
	const tag = deviceName + ".ExpansionSendDiagStatus"
	if ca.supportedFeatures&FeatureExtendedDiagnostic == 0 {
		ca.Device.Log.Debugf("%s feature is not supported", tag)
		return nil
	}
	request := mdb.MustPacketFromHex("0f05", true)
	response := mdb.Packet{}
	err := ca.Device.Tx(request, &response)
	if err != nil {
		return err
	}
	dr, es := parseDiagResult(response.Bytes(), ca.Device.ByteOrder)
	ca.Device.Log.Infof("%s result=%s (%s)", tag, dr.Error(), es)
	if result != nil {
		*result = dr
	}
	return nil
}

func (ca *CoinAcceptor) EnableAccept(maximumNominal currency.Amount) (err error) {
	enableBitset := uint16(0)
	if maximumNominal != 0 {
		for i, n := range ca.nominals {
			if n == 0 {
				continue
			}
			if currency.Amount(n) <= maximumNominal {
				enableBitset |= 1 << uint(i)
			}
		}
	}
	buf := [5]byte{0x0c}
	ca.Device.ByteOrder.PutUint16(buf[1:], enableBitset)
	ca.Device.ByteOrder.PutUint16(buf[3:], enableBitset)
	request := mdb.MustPacketFromBytes(buf[:], true)
	if err = ca.Device.Tx(request, nil); err != nil {
		return fmt.Errorf("bill. send enable accept packet not complete. (%v)", err)
	}
	return nil
}

func (ca *CoinAcceptor) DisableAccept() {
	buf := [5]byte{0x0c, 0x00, 0x00, 0x00, 0x00}
	request := mdb.MustPacketFromBytes(buf[:], true)
	if err := ca.Device.Tx(request, nil); err != nil {
		ca.Device.TeleError(fmt.Errorf("bill. send disable accept packet not complete. (%v)", err))
	}
}

// -----------------------------------------------------------------

func (ca *CoinAcceptor) AcceptMax(maxCoin currency.Amount) engine.Doer {
	enableBitset := uint16(0)

	if maxCoin != 0 {
		for i, n := range ca.nominals {
			if n == 0 {
				continue
			}
			if currency.Amount(n) <= maxCoin {
				enableBitset |= 1 << uint(i)
			}
		}
	}

	return ca.NewCoinType(enableBitset, 0xffff)
}

func (ca *CoinAcceptor) SupportedNominals() []currency.Nominal {
	ns := make([]currency.Nominal, 0, TypeCount)
	for _, n := range ca.nominals {
		if n != 0 {
			ns = append(ns, n)
		}
	}
	return ns
}

func (ca *CoinAcceptor) Tubes() *currency.NominalGroup {
	ca.tubesmu.Lock()
	result := ca.tubes.Copy()
	ca.tubesmu.Unlock()
	return result
}

func (ca *CoinAcceptor) NewCoinType(accept, dispense uint16) engine.Doer {
	buf := [5]byte{0x0c}
	ca.Device.ByteOrder.PutUint16(buf[1:], accept)
	ca.Device.ByteOrder.PutUint16(buf[3:], dispense)
	request := mdb.MustPacketFromBytes(buf[:], true)
	return engine.Func0{Name: deviceName + ".CoinType", F: func() error {
		return ca.Device.TxKnown(request, nil)
	}}
}

func (ca *CoinAcceptor) nominalCoinType(nominal currency.Nominal) int8 {
	for ct, n := range ca.nominals {
		if n == nominal && ((1<<uint(ct))&ca.typeRouting != 0) {
			return int8(ct)
		}
	}
	return -1
}

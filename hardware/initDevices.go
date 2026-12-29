package hardware

import (
	"context"
	"sync"

	"github.com/AlexTransit/vender/hardware/mdb/bill"
	"github.com/AlexTransit/vender/hardware/mdb/coin"
	"github.com/AlexTransit/vender/hardware/mdb/evend"
	"github.com/AlexTransit/vender/helpers"
	"github.com/AlexTransit/vender/internal/state"
)

func InitMDBDevices(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	errch := make(chan error, 16)
	wg := sync.WaitGroup{}

	// enum functions register devices in-place; errors are logged via g.Error.
	enum := func(f func(context.Context) error) {
		wg.Add(1)
		go helpers.WrapErrChan(&wg, errch, func() error { f(ctx); return nil })
	}

	for _, rd := range g.Config.Hardware.EvendDevices {
		if rd.Disabled {
			continue
		}
		switch rd.Name {
		case "bill":
			enum(bill.Enum)
		case "coin":
			enum(coin.InitDevice)
		case "evend.conveyor":
			enum(evend.EnumConveyor)
		case "evend.cup":
			enum(evend.EnumCup)
		case "evend.elevator":
			enum(evend.EnumElevator)
		case "evend.espresso":
			enum(evend.EnumEspresso)
		case "evend.mixer":
			enum(evend.EnumMixer)
		case "evend.valve":
			enum(evend.EnumValve)
		case "evend.multihopper":
			enum(evend.EnumMultiHopper)
		case "evend.hopper1":
			enum(hopper1)
		case "evend.hopper2":
			enum(hopper2)
		case "evend.hopper3":
			enum(hopper3)
		case "evend.hopper4":
			enum(hopper4)
		case "evend.hopper5":
			enum(hopper5)
		case "evend.hopper6":
			enum(hopper6)
		case "evend.hopper7":
			enum(hopper7)
		case "evend.hopper8":
			enum(hopper8)
		default:
			// unhandled device names are reported by g.CheckDevices()
		}
	}
	wg.Wait()
	errch <- g.CheckDevices()
	close(errch)
	return helpers.FoldErrChan(errch)
}

func hopper1(ctx context.Context) error { return evend.EnumHopper(ctx, 1) }
func hopper2(ctx context.Context) error { return evend.EnumHopper(ctx, 2) }
func hopper3(ctx context.Context) error { return evend.EnumHopper(ctx, 3) }
func hopper4(ctx context.Context) error { return evend.EnumHopper(ctx, 4) }
func hopper5(ctx context.Context) error { return evend.EnumHopper(ctx, 5) }
func hopper6(ctx context.Context) error { return evend.EnumHopper(ctx, 6) }
func hopper7(ctx context.Context) error { return evend.EnumHopper(ctx, 7) }
func hopper8(ctx context.Context) error { return evend.EnumHopper(ctx, 8) }
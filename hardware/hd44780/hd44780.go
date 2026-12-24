package hd44780

import (
	"strconv"
	"strings"
	"time"

	"github.com/juju/errors"
	"github.com/temoto/gpio-cdev-go"
)

type Command byte

const (
	CommandClear   Command = 0x01
	CommandReturn  Command = 0x02
	CommandControl Command = 0x08
	CommandAddress Command = 0x80
)

type Control byte

const (
	ControlOn         Control = 0x04
	ControlUnderscore Control = 0x02
	ControlBlink      Control = 0x01
)
const ddramWidth = 0x40

type LCD struct {
	control Control
	groups  []*lineGroup
	pin_rs  gpio.LineSetFunc // command/data, aliases: A0, RS
	pin_rw  gpio.LineSetFunc // read/write
	pin_e   gpio.LineSetFunc // enable
	pin_d4  gpio.LineSetFunc
	pin_d5  gpio.LineSetFunc
	pin_d6  gpio.LineSetFunc
	pin_d7  gpio.LineSetFunc
}

// lineGroup is one gpiochip with the LCD lines requested on it. The pins of
// one display may live on different gpiochips, so each distinct chip in the
// pinmap gets its own group.
type lineGroup struct {
	chipName string // gpiochip device path, for diagnostics
	chip     gpio.Chiper
	pins     gpio.Lineser
}

type PinMap struct {
	RS string `hcl:"rs"`
	RW string `hcl:"rw"`
	E  string `hcl:"e"`
	D4 string `hcl:"d4"`
	D5 string `hcl:"d5"`
	D6 string `hcl:"d6"`
	D7 string `hcl:"d7"`
}

// pinRef is a parsed pinmap value: a plain line number ("13", resolved on the
// chip passed to Init) or a chip-qualified reference ("/dev/gpiochip1:13").
type pinRef struct {
	chip string // gpiochip device path
	line uint32
}

func parsePinRef(s, defaultChip string) (pinRef, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return pinRef{}, errors.Errorf("empty pin value, expected line number or chip:line")
	}
	chip := defaultChip
	lineStr := s
	if i := strings.IndexByte(s, ':'); i >= 0 {
		chip = strings.TrimSpace(s[:i])
		lineStr = strings.TrimSpace(s[i+1:])
		if chip == "" {
			return pinRef{}, errors.Errorf("empty gpiochip in pin=%q", s)
		}
	}
	line, err := strconv.ParseUint(lineStr, 10, 32)
	if err != nil {
		return pinRef{}, errors.Annotatef(err, "pin line=%q expected number", lineStr)
	}
	return pinRef{chip: chip, line: uint32(line)}, nil
}

// Init opens the LCD pins. Each pinmap value is either a plain line number
// ("13", resolved on the chipName argument) or a chip-qualified reference
// ("/dev/gpiochip1:13"), so the display can use pins spread across several
// gpiochips. On any failure all already opened chips/lines are closed.
func (lcd *LCD) Init(chipName string, pinmap PinMap) error {
	if strings.TrimSpace(chipName) == "" {
		return errors.Errorf("config: hd44780.pin_chip is empty")
	}
	values := []string{pinmap.RS, pinmap.RW, pinmap.E, pinmap.D4, pinmap.D5, pinmap.D6, pinmap.D7}
	refs := make([]pinRef, 0, len(values))
	for _, v := range values {
		r, err := parsePinRef(v, chipName)
		if err != nil {
			return errors.Annotate(err, "config: hd44780.pinmap")
		}
		refs = append(refs, r)
	}

	// group lines per chip, chips in order of first appearance — deterministic
	chipNames := make([]string, 0, len(refs))
	chipLines := make(map[string][]uint32)
	for _, r := range refs {
		if _, ok := chipLines[r.chip]; !ok {
			chipNames = append(chipNames, r.chip)
		}
		chipLines[r.chip] = append(chipLines[r.chip], r.line)
	}

	for _, name := range chipNames {
		ch, err := gpio.Open(name, "lcd")
		if err != nil {
			lcd.closeGroups()
			return errors.Annotatef(err, "open gpiochip=%s", name)
		}
		g := &lineGroup{chipName: name, chip: ch}
		pins, err := ch.OpenLines(gpio.GPIOHANDLE_REQUEST_OUTPUT, "lcd", chipLines[name]...)
		if err != nil {
			g.chip.Close() //nolint:errcheck
			lcd.closeGroups()
			return errors.Annotatef(err, "open lines chip=%s lines=%v", name, chipLines[name])
		}
		g.pins = pins
		lcd.groups = append(lcd.groups, g)
	}

	// setter[i] corresponds to refs[i]; groups are searched by chip name so a
	// line number shared by two chips still resolves to the right handle.
	setters := make([]gpio.LineSetFunc, len(refs))
	for i, r := range refs {
		for _, g := range lcd.groups {
			if g.chipName != r.chip {
				continue
			}
			setters[i] = g.pins.SetFunc(r.line)
			break
		}
		if setters[i] == nil {
			panic("code error pin=" + r.chip + ":" + strconv.FormatUint(uint64(r.line), 10) + " not opened")
		}
	}
	lcd.pin_rs, lcd.pin_rw, lcd.pin_e = setters[0], setters[1], setters[2]
	lcd.pin_d4, lcd.pin_d5, lcd.pin_d6, lcd.pin_d7 = setters[3], setters[4], setters[5], setters[6]

	lcd.init4()
	return nil
}

func (lcd *LCD) closeGroups() {
	for _, g := range lcd.groups {
		if g.pins != nil {
			g.pins.Close() //nolint:errcheck
		}
		if g.chip != nil {
			g.chip.Close() //nolint:errcheck
		}
	}
	lcd.groups = nil
}

func (lcd *LCD) flush() {
	for _, g := range lcd.groups {
		if g.pins != nil {
			_ = g.pins.Flush() //nolint:errcheck
		}
	}
}

func (lcd *LCD) setAllPins(b byte) {
	lcd.pin_rs(b)
	lcd.pin_rw(b)
	lcd.pin_e(b)
	lcd.pin_d4(b)
	lcd.pin_d5(b)
	lcd.pin_d6(b)
	lcd.pin_d7(b)
	lcd.flush()
}

func (lcd *LCD) blinkE() {
	lcd.pin_e(1)
	// FIXME check error
	lcd.flush()
	time.Sleep(1 * time.Microsecond)
	lcd.pin_e(0)
	// FIXME check error
	lcd.flush()
	time.Sleep(1 * time.Microsecond)
}

func (lcd *LCD) send4(rs, d4, d5, d6, d7 byte) {
	// log.Printf("sn4 %v %v %v %v %v\n", rs, d7, d6, d5, d4)
	lcd.pin_rs(rs)
	lcd.pin_d4(d4)
	lcd.pin_d5(d5)
	lcd.pin_d6(d6)
	lcd.pin_d7(d7)
	lcd.blinkE()
}

func (lcd *LCD) init4() {
	time.Sleep(20 * time.Millisecond)

	// special sequence
	lcd.Command(0x33)
	lcd.Command(0x32)

	lcd.SetFunction(false)
	lcd.SetControl(0) // off
	lcd.SetControl(ControlOn)
	lcd.Clear()
	lcd.SetEntryMode(true, false)
}

func bb(b, bit byte) byte {
	if b&(1<<bit) == 0 {
		return 0
	}
	return 1
}

func (lcd *LCD) Command(c Command) {
	b := byte(c)
	// log.Printf("cmd %0x\n", b)
	lcd.send4(0, bb(b, 4), bb(b, 5), bb(b, 6), bb(b, 7))
	time.Sleep(40 * time.Microsecond)
	lcd.send4(0, bb(b, 0), bb(b, 1), bb(b, 2), bb(b, 3))
	// TODO poll busy flag
	time.Sleep(40 * time.Microsecond)
	lcd.setAllPins(0)
}

func (lcd *LCD) Data(b byte) {
	// log.Printf("dat %0x\n", b)
	lcd.send4(1, bb(b, 4), bb(b, 5), bb(b, 6), bb(b, 7))
	time.Sleep(40 * time.Microsecond)
	lcd.send4(1, bb(b, 0), bb(b, 1), bb(b, 2), bb(b, 3))
	// TODO poll busy flag
	time.Sleep(40 * time.Microsecond)
	lcd.setAllPins(0)
}

func (lcd *LCD) Write(bs []byte) {
	for _, b := range bs {
		lcd.Data(b)
	}
}

func (lcd *LCD) Clear() {
	lcd.Command(CommandClear)
	// TODO poll busy flag
	time.Sleep(2 * time.Millisecond)
}

func (lcd *LCD) Return() {
	lcd.Command(CommandReturn)
}

func (lcd *LCD) SetEntryMode(right, shift bool) {
	var cmd Command = 0x04
	if right {
		cmd |= 0x02
	}
	if shift {
		cmd |= 0x01
	}
	lcd.Command(cmd)
}

func (lcd *LCD) Control() Control {
	return lcd.control
}

func (lcd *LCD) SetControl(new Control) Control {
	old := lcd.control
	lcd.control = new
	lcd.Command(CommandControl | Command(new))
	return old
}

func (lcd *LCD) SetFunction(bits8 bool) {
	var cmd Command = 0x28
	if bits8 {
		cmd |= 0x10
	}
	lcd.Command(cmd)
}

func (lcd *LCD) CursorYX(row uint8, column uint8) bool {
	if !(row > 0 && row <= 2) {
		return false
	}
	if !(column > 0 && column <= 16) {
		return false
	}
	addr := (row-1)*ddramWidth + (column - 1)
	lcd.Command(CommandAddress | Command(addr))
	return true
}

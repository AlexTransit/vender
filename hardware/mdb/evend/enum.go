package evend

import (
	"context"
	"strconv"

	"github.com/AlexTransit/vender/internal/state"
)

func EnumHopper(ctx context.Context, hNo int) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceHopper{}
	addr := uint8(0x40 + (hNo-1)*8)
	suffix := strconv.Itoa(hNo)
	g.RegisterDevice("evend.hopper"+suffix, dev, func() error { return dev.init(ctx, addr, suffix) })
	return nil
}

func EnumMultiHopper(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceMultiHopper{}
	g.RegisterDevice("evend.multihopper", dev, func() error { return dev.init(ctx) })
	return nil
}

func EnumValve(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	// dev := &DeviceValve{}
	dev := &EValve
	g.RegisterDevice("evend.valve", dev, func() error { return dev.init(ctx) })
	return nil
}

func EnumMixer(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceMixer{}
	g.RegisterDevice("evend.mixer", dev, func() error { return dev.init(ctx) })
	return nil
}

func EnumEspresso(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceEspresso{}
	g.RegisterDevice("evend.espresso", dev, func() error { return dev.init(ctx) })
	return nil
}

func EnumElevator(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceElevator{}
	g.RegisterDevice("evend.elevator", dev, func() error { return dev.init(ctx) })
	return nil
}

func EnumCup(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceCup{}
	g.RegisterDevice("evend.cup", dev, func() error { return dev.init(ctx) })
	return nil
}

func EnumConveyor(ctx context.Context) error {
	g := state.GetGlobal(ctx)
	dev := &DeviceConveyor{}
	g.RegisterDevice("evend.conveyor", dev, func() error { return dev.init(ctx) })
	return nil
}

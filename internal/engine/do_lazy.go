package engine

import (
	"context"
	"sync"

	"github.com/juju/errors"
)

func Force(d Doer) (Doer, bool, error) {
	if f, ok := d.(Forcer); ok {
		newDoer, forced, err := f.Force()
		// log.Printf("Force d=%s -> new=%v forced=%t err=%v", d.String(), new, forced, err)
		if err != nil {
			return nil, forced, errors.Annotatef(err, "Force %s", d.String())
		}
		return newDoer, forced, nil
	}
	// log.Printf("Force d=%s -> NA", d.String())
	return d, false, nil
}

type Forcer interface{ Force() (Doer, bool, error) }

type Lazy struct {
	Name  string
	mu    sync.Mutex
	r     func(string) (Doer, error)
	cache Doer
	// ErrorF map[int32]func(context.Context) error
	ErrorF map[string]Doer
}

// FixErrorAction implements [Doer].
func (l *Lazy) FixErrorAction(code string) Doer {
	return nil
}

// AddErrorAction implements [Doer].
func (l *Lazy) AddErrorAction(code string, d Doer, skipMain bool) {
	panic("unimplemented")
}

func (l *Lazy) Force() (d Doer, forced bool, err error) {
	l.mu.Lock()
	d = l.cache
	if d == nil {
		d, err = l.r(l.Name)
		if err == nil {
			// log.Printf("lazy.force store %#v", d)
			l.cache = d
		}
	}
	l.mu.Unlock()
	return
}

func (l *Lazy) Validate() error {
	d, _, err := l.Force()
	if err != nil {
		return err
	}
	return d.Validate()
}

func (l *Lazy) Calculation() float64 {
	d, _, err := l.Force()
	if err != nil {
		return float64(0)
	}
	return d.Calculation()
}

func (l *Lazy) Do(ctx context.Context) error {
	d, _, err := l.Force()
	if err != nil {
		return err
	}
	return GetGlobal(ctx).Exec(ctx, d)
}

func (l *Lazy) String() string { return l.Name }

func (seq *Seq) Force() (Doer, bool, error) {
	result := seq.cloneEmpty()
	forcedAny := false
	for _, child := range seq.items {
		newDoer, forced, err := Force(child)
		if err != nil {
			return nil, forced, errors.Annotatef(err, FmtErrContext, child.String())
		}
		forcedAny = forcedAny || forced
		result.Append(newDoer)
	}
	if !forcedAny {
		seq.setItems(result.items)
		return seq, false, nil
	}
	return result, true, nil
}

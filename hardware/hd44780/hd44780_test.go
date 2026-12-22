package hd44780

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParsePinRef(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		defaultChip string
		wantChip    string
		wantLine    uint32
		wantErr     bool
	}{
		{
			name:        "plain line number uses default chip",
			input:       "13",
			defaultChip: "/dev/gpiochip0",
			wantChip:    "/dev/gpiochip0",
			wantLine:    13,
		},
		{
			name:        "chip-qualified reference",
			input:       "/dev/gpiochip1:5",
			defaultChip: "/dev/gpiochip0",
			wantChip:    "/dev/gpiochip1",
			wantLine:    5,
		},
		{
			name:        "whitespace trimmed",
			input:       "  7  ",
			defaultChip: "/dev/gpiochip0",
			wantChip:    "/dev/gpiochip0",
			wantLine:    7,
		},
		{
			name:        "chip with whitespace",
			input:       " /dev/gpiochip2 : 9 ",
			defaultChip: "/dev/gpiochip0",
			wantChip:    "/dev/gpiochip2",
			wantLine:    9,
		},
		{
			name:        "empty input",
			input:       "",
			defaultChip: "/dev/gpiochip0",
			wantErr:     true,
		},
		{
			name:        "invalid line number",
			input:       "abc",
			defaultChip: "/dev/gpiochip0",
			wantErr:     true,
		},
		{
			name:        "invalid chip-qualified line",
			input:       "/dev/gpiochip1:xyz",
			defaultChip: "/dev/gpiochip0",
			wantErr:     true,
		},
		{
			name:        "empty chip in qualified ref",
			input:       ":5",
			defaultChip: "/dev/gpiochip0",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePinRef(tt.input, tt.defaultChip)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantChip, got.chip)
			require.Equal(t, tt.wantLine, got.line)
		})
	}
}

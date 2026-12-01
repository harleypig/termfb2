package common

import "testing"

func TestSequenceText(t *testing.T) {
	tests := []struct {
		name             string
		sequence, number string
		want             string
	}{
		{"name and number", "Foundation", "2", "Foundation #2"},
		{"name alone", "Foundation", "", "Foundation"},
		{"number without a name", "", "2", ""},
		{"neither", "", "", ""},
		{"a fraction", "Foundation", "1.5", "Foundation #1.5"},
		{"a number that is not one", "Foundation", "II", "Foundation #II"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := BookRecord{Sequence: test.sequence, SequenceNumber: test.number}
			if got := b.SequenceText(); got != test.want {
				t.Errorf("SequenceText() = %q, want %q", got, test.want)
			}
		})
	}
}

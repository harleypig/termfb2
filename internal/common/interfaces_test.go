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

func TestBookRecordPercent(t *testing.T) {
	tests := []struct {
		name string
		b    BookRecord
		want int
	}{
		{"at the end of its book", BookRecord{LineLast: 106, LineTotal: 121, AtEnd: true}, 100},
		{"not at the end", BookRecord{LineLast: 106, LineTotal: 121}, PercentRead(106, 121)},
		{"saved by an earlier version at the last line", BookRecord{LineLast: 120, LineTotal: 121}, 100},
		{"at the end with no lines", BookRecord{AtEnd: true}, 0},
		{"new", BookRecord{}, 0},
		// issue #173: a changed file takes away only "read to the end"
		{"file changed, in the middle", BookRecord{LineLast: 50, LineTotal: 121, FileChanged: true}, PercentRead(50, 121)},
		{"file changed, at the end", BookRecord{LineLast: 106, LineTotal: 121, AtEnd: true, FileChanged: true}, PercentRead(106, 121)},
		{"file changed, at the last line", BookRecord{LineLast: 120, LineTotal: 121, FileChanged: true}, 99},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.b.Percent(); got != tt.want {
				t.Errorf("Percent of %+v = %d, want %d", tt.b, got, tt.want)
			}
		})
	}
}

package ranch_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
)

func TestNew(t *testing.T) {
	t.Run("should_reject_screen_mode_when_it_carries_unknown_bits", func(t *testing.T) {
		_, err := ranch.New(ranch.Options{ScreenMode: ranch.InlineRenderer | ranch.AltRenderer | 8})

		if !errors.Is(err, ranch.ErrScreenMode) {
			t.Fatalf("New() error = %v, want ErrScreenMode", err)
		}
	})

	t.Run("should_return_runtime_when_options_are_valid", func(t *testing.T) {
		runtime, err := ranch.New(ranch.Options{ScreenMode: ranch.InlineRenderer})

		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		if runtime == nil {
			t.Fatalf("New() runtime = nil, want a runtime")
		}
	})
}

func TestRender(t *testing.T) {
	t.Run("should_reject_argument_when_it_is_neither_component_nor_element", func(t *testing.T) {
		runtime, err := ranch.New(ranch.Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}

		err = runtime.Render(42)

		const want = "ranch: Render does not accept int"
		if err == nil || err.Error() != want {
			t.Fatalf("Render(42) error = %v, want %q", err, want)
		}
		if !errors.Is(err, ranch.ErrApplicationType) {
			t.Fatalf("Render(42) error = %v, want ErrApplicationType", err)
		}
	})
}

func TestTableAlias(t *testing.T) {
	t.Run("should_build_a_table_from_the_root_package", func(t *testing.T) {
		type row struct{ name string }
		table := ranch.Table[row]{
			Columns: []element.Column[row]{
				{
					Title: "NAME",
					Width: 4,
					Align: ranch.TableAlignRight,
					Cell: func(r row, _ int) ranch.Element {
						return ranch.Text{Child: r.name}
					},
				},
			},
			Rows:  []row{{name: "ab"}},
			Style: ranch.TableStyle{Padding: -1},
		}

		got := table.Measure(ranch.Constraints{MaxWidth: 20})

		if got.Width != 4 || got.Height != 2 {
			t.Fatalf("Measure() = %v, want width 4 and height 2", got)
		}
	})
}

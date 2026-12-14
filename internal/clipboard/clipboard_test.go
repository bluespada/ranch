package clipboard

import (
	"errors"
	"testing"
)

// errNotFound stands for a lookup that found nothing.
var errNotFound = errors.New("not found")

func TestOSC52(t *testing.T) {
	t.Run("should_encode_the_text_in_base64", func(t *testing.T) {
		if got := OSC52("hi"); got != "\x1b]52;c;aGk=\a" {
			t.Fatalf("OSC52(hi) = %q, want %q", got, "\x1b]52;c;aGk=\a")
		}
	})

	t.Run("should_encode_an_empty_selection", func(t *testing.T) {
		if got := OSC52(""); got != "\x1b]52;c;\a" {
			t.Fatalf("OSC52() = %q, want %q", got, "\x1b]52;c;\a")
		}
	})
}

func TestResolve(t *testing.T) {
	t.Run("should_pick_the_first_installed_program", func(t *testing.T) {
		look := func(name string) (string, error) {
			if name == "xclip" {
				return "/bin/xclip", nil
			}
			return "", errNotFound
		}

		target := resolve(look, "linux")

		if !target.Available() {
			t.Fatalf("Available() = false, want true")
		}
		if target.command[0] != "/bin/xclip" {
			t.Fatalf("command = %v, want /bin/xclip first", target.command)
		}
		if len(target.command) != 3 || target.command[1] != "-selection" || target.command[2] != "clipboard" {
			t.Fatalf("command = %v, want the clipboard selection arguments", target.command)
		}
	})

	t.Run("should_prefer_wl_copy_when_both_are_installed", func(t *testing.T) {
		look := func(name string) (string, error) { return "/bin/" + name, nil }

		target := resolve(look, "linux")

		if target.command[0] != "/bin/wl-copy" {
			t.Fatalf("command = %v, want /bin/wl-copy first", target.command)
		}
	})

	t.Run("should_report_no_program_when_nothing_is_installed", func(t *testing.T) {
		look := func(string) (string, error) { return "", errNotFound }

		if target := resolve(look, "linux"); target.Available() {
			t.Fatalf("Available() = true, want false")
		}
	})

	t.Run("should_use_pbcopy_on_mac_os", func(t *testing.T) {
		look := func(name string) (string, error) { return "/usr/bin/" + name, nil }

		target := resolve(look, "darwin")

		if target.command[0] != "/usr/bin/pbcopy" {
			t.Fatalf("command = %v, want /usr/bin/pbcopy", target.command)
		}
	})
}

func TestTargetCopy(t *testing.T) {
	t.Run("should_report_no_error_when_the_program_succeeds", func(t *testing.T) {
		target := Target{command: []string{"true"}}

		if err := target.Copy("hi"); err != nil {
			t.Fatalf("Copy() error = %v, want nil", err)
		}
	})

	t.Run("should_report_the_program_error_when_it_fails", func(t *testing.T) {
		target := Target{command: []string{"false"}}

		if err := target.Copy("hi"); err == nil {
			t.Fatalf("Copy() error = nil, want the program failure")
		}
	})

	t.Run("should_copy_nothing_when_no_program_was_found", func(t *testing.T) {
		var target Target

		if err := target.Copy("hi"); err != nil {
			t.Fatalf("Copy() error = %v, want nil", err)
		}
	})
}

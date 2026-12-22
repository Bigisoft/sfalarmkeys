// sfalarmkeys: while a clock alarm (or timer) is ringing on Sailfish OS, a
// press of either volume key dismisses it, like the on-screen "Dismiss":
// a repeating alarm stays set for its next day. The power key keeps its
// normal snooze behaviour.
//
// How: timed hands a ringing alarm to the alarm UI with
// com.nokia.voland.open((uua{ss}a(a{ss}))) on the user's session bus and
// takes it away with close(u). This service watches those calls as a bus
// monitor, reads the volume keys from evdev without grabbing them, and
// dismisses by answering timed like the on-screen "Dismiss" does
// (com.nokia.time.dialog_response(cookie, -2) on the system bus), then
// closes the dialog with com.nokia.voland.close(cookie). An alarm answered
// on the screen (or snoozed with the power key) gets no close() from timed,
// so the answers themselves (dialog_response calls) are watched too, on the
// system bus, and such an alarm is forgotten at once.
// Runs as root (evdev and bus monitoring need it).
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	keyVolumeDown = 114
	keyVolumeUp   = 115
	evKey         = 1
	maxRinging    = 30 * time.Minute // forget alarms that never got a close()
)

// The user whose alarms these are: the first user (uid 100000 on Sailfish),
// or else the user who is logged in when the service starts.
var runtimeDir, userUID, userGID, userHome = sessionUser()

func sessionUser() (dir string, uid, gid uint32, home string) {
	dir, uid, gid, home = "/run/user/100000", 100000, 100000, "/home/defaultuser"
	if _, err := os.Stat(dir); err != nil {
		if m, _ := filepath.Glob("/run/user/[1-9]*/dbus/user_bus_socket"); len(m) > 0 {
			d := filepath.Dir(filepath.Dir(m[0]))
			if fi, err := os.Stat(d); err == nil {
				if st, ok := fi.Sys().(*syscall.Stat_t); ok {
					dir, uid, gid = d, st.Uid, st.Gid
				}
			}
		}
	}
	if u, err := user.LookupId(fmt.Sprint(uid)); err == nil && u.HomeDir != "" {
		home = u.HomeDir
	}
	return
}

var busAddr = envOr("SFALARMKEYS_BUS", "unix:path="+runtimeDir+"/dbus/user_bus_socket")

var sysBusAddr = envOr("SFALARMKEYS_SYSTEM_BUS", "unix:path=/run/dbus/system_bus_socket")

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

type ringing struct {
	mu      sync.Mutex
	cookies map[uint32]time.Time
}

// add notes an alarm that started ringing at t.
func (r *ringing) add(c uint32, t time.Time) {
	r.mu.Lock()
	r.cookies[c] = t
	r.mu.Unlock()
}

// del forgets an alarm; false if it was not known.
func (r *ringing) del(c uint32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, known := r.cookies[c]
	delete(r.cookies, c)
	return known
}

// take returns and forgets all alarms that are ringing now, with the time
// each started.
func (r *ringing) take() map[uint32]time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uint32]time.Time{}
	for c, t := range r.cookies {
		if time.Since(t) < maxRinging {
			out[c] = t
		}
		delete(r.cookies, c)
	}
	return out
}

var alarms = &ringing{cookies: map[uint32]time.Time{}}

// ---------- alarm tracking on the session bus ----------

// reminder walks a decoded open() argument and returns the cookie and the
// alarm type attribute. The struct is (cookie, flags, attributes, buttons).
func reminder(v interface{}) (cookie uint32, typ string, ok bool) {
	switch x := v.(type) {
	case dbus.Variant:
		return reminder(x.Value())
	case []interface{}:
		if len(x) >= 3 {
			if c, isU := x[0].(uint32); isU {
				if attrs, isMap := x[2].(map[string]string); isMap {
					return c, attrs["type"], true
				}
				return c, "", true
			}
		}
	}
	return 0, "", false
}

func watchAlarms() error {
	mon, err := dbus.Connect(busAddr)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer mon.Close()
	ctl, err := dbus.Connect(busAddr)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer ctl.Close()
	dismiss = func(c uint32) error {
		// The answer the on-screen "Dismiss" gives timed: dialog_response(cookie, -2).
		// (com.jolla.alarm.ui.dismiss and timed's dismiss() only work on a
		// snoozed alarm; for a ringing one timed returns false and nothing happens.)
		sys, err := dbus.Connect(sysBusAddr)
		if err != nil {
			return fmt.Errorf("system bus: %w", err)
		}
		defer sys.Close()
		var ok bool
		if err := sys.Object("com.nokia.time", "/com/nokia/time").
			Call("com.nokia.time.dialog_response", 0, c, int32(-2)).Store(&ok); err != nil {
			return fmt.Errorf("dialog_response: %w", err)
		}
		if !ok {
			return fmt.Errorf("alarm %d: %w", c, errRefused)
		}
		// timed does not take the dialog away after an answer it got from
		// someone else, so close it the way timed would: the alarm UI stops
		// ringing and hides without sending an answer of its own.
		if err := ctl.Object("com.nokia.voland", "/com/nokia/voland").
			Call("com.nokia.voland.close", 0, c).Err; err != nil {
			return fmt.Errorf("answered, but closing the alarm dialog failed: %w", err)
		}
		return nil
	}

	rules := []string{
		"type='method_call',interface='com.nokia.voland',member='open'",
		"type='method_call',interface='com.nokia.voland',member='close'",
	}
	if c := mon.BusObject().Call("org.freedesktop.DBus.Monitoring.BecomeMonitor", 0, rules, uint32(0)); c.Err != nil {
		return fmt.Errorf("become monitor: %w", c.Err)
	}
	ch := make(chan *dbus.Message, 32)
	mon.Eavesdrop(ch)
	log.Printf("sfalarmkeys: watching alarms on %s", busAddr)
	for msg := range ch {
		member, _ := msg.Headers[dbus.FieldMember].Value().(string)
		switch member {
		case "open":
			var args []interface{}
			for _, b := range msg.Body {
				// open(av): godbus decodes an array of variants as []dbus.Variant
				if vs, isVars := b.([]dbus.Variant); isVars {
					for _, v := range vs {
						args = append(args, v)
					}
					continue
				}
				if list, isList := b.([]interface{}); isList && len(list) > 0 {
					if _, isVar := list[0].(dbus.Variant); isVar {
						args = append(args, list...) // open(av)
						continue
					}
				}
				args = append(args, b)
			}
			for _, a := range args {
				c, typ, ok := reminder(a)
				if !ok {
					continue
				}
				// clock alarms and timers; leave calendar and call reminders alone
				if typ == "clock" || typ == "countdown" || typ == "" {
					alarms.add(c, time.Now())
					go saveVolume()
					log.Printf("alarm ringing (type %q)", typ)
				}
			}
		case "close":
			if len(msg.Body) > 0 {
				if c, ok := msg.Body[0].(uint32); ok {
					if alarms.del(c) {
						log.Printf("alarm %d closed", c)
					}
				}
			}
		}
	}
	return fmt.Errorf("monitor connection closed")
}

var dismiss = func(uint32) error { return fmt.Errorf("not connected") }

// timed's "no" to an answer: the alarm is not waiting for one (any more)
var errRefused = errors.New("timed refused the answer")

// watchAnswers forgets an alarm as soon as anyone answers it. The alarm
// screen's Dismiss and Snooze, and the power key's snooze, tell timed with
// dialog_response(cookie, button) on the system bus; timed sends no close()
// for those, and a volume key pressed later must not answer such an alarm
// again (that would dismiss a snoozed one) or put an old volume back.
func watchAnswers() error {
	mon, err := dbus.Connect(sysBusAddr)
	if err != nil {
		return fmt.Errorf("system bus: %w", err)
	}
	defer mon.Close()
	rules := []string{"type='method_call',interface='com.nokia.time',member='dialog_response'"}
	if c := mon.BusObject().Call("org.freedesktop.DBus.Monitoring.BecomeMonitor", 0, rules, uint32(0)); c.Err != nil {
		return fmt.Errorf("system bus: become monitor: %w", c.Err)
	}
	ch := make(chan *dbus.Message, 32)
	mon.Eavesdrop(ch)
	for msg := range ch {
		if len(msg.Body) == 0 {
			continue
		}
		if c, ok := msg.Body[0].(uint32); ok && alarms.del(c) {
			log.Printf("alarm %d answered", c)
		}
	}
	return fmt.Errorf("system bus: monitor connection closed")
}

// ---------- volume keys from evdev ----------

// volumeDevices lists event devices that report a volume key.
func volumeDevices() []string {
	var out []string
	caps, _ := filepath.Glob("/sys/class/input/event*/device/capabilities/key")
	for _, p := range caps {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if hasKey(strings.Fields(string(b)), keyVolumeDown) || hasKey(strings.Fields(string(b)), keyVolumeUp) {
			ev := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p))))
			out = append(out, "/dev/input/"+ev)
		}
	}
	return out
}

// hasKey checks a key bit in the sysfs bitmap (hex words, most significant first).
func hasKey(words []string, key int) bool {
	idx := len(words) - 1 - key/64
	if idx < 0 || idx >= len(words) {
		return false
	}
	var w uint64
	fmt.Sscanf(words[idx], "%x", &w)
	return w&(1<<(uint(key)%64)) != 0
}

func readKeys(dev string) {
	for {
		f, err := os.Open(dev)
		if err != nil {
			log.Printf("open %s: %v", dev, err)
			time.Sleep(30 * time.Second)
			continue
		}
		buf := make([]byte, 24) // struct input_event on 64-bit
		for {
			if _, err := f.Read(buf); err != nil {
				log.Printf("read %s: %v", dev, err)
				break
			}
			typ := binary.LittleEndian.Uint16(buf[16:])
			code := binary.LittleEndian.Uint16(buf[18:])
			value := int32(binary.LittleEndian.Uint32(buf[20:]))
			if typ == evKey && value == 1 && (code == keyVolumeDown || code == keyVolumeUp) {
				dismissed := false
				for c, since := range alarms.take() {
					err := dismiss(c)
					switch {
					case err == nil:
						dismissed = true
						log.Printf("alarm dismissed by volume key")
					case errors.Is(err, errRefused):
						// answered elsewhere already: not ringing, forget it
						log.Printf("dismiss: %v", err)
					default:
						log.Printf("dismiss failed: %v", err)
						// maybe still ringing: let the next press try again,
						// within the time this alarm had left
						alarms.add(c, since)
					}
				}
				// only a key press that dismissed an alarm is undone
				if dismissed {
					go restoreVolume()
				}
			}
		}
		f.Close()
		time.Sleep(5 * time.Second)
	}
}

// ---------- volume restore ----------

// The volume keys also step the volume. To undo that, the step is saved when
// an alarm starts ringing and put back after a volume key dismissed it. The
// MainVolume2 interface lives on PulseAudio's private D-Bus socket, which
// only the user may use, so it is reached through a helper run as that user.

var pulseAddr = "unix:path=" + runtimeDir + "/pulse/dbus-socket"

// runAsUser reads ("get") or sets ("set", N) the MainVolume2 step with
// dbus-send run as the user (godbus does not talk to this peer socket).
func runAsUser(args ...string) (string, error) {
	base := []string{"--peer=" + pulseAddr, "--print-reply", "/com/meego/mainvolume2"}
	var cmd *exec.Cmd
	switch {
	case len(args) == 1 && args[0] == "get":
		cmd = exec.Command("dbus-send", append(base, "org.freedesktop.DBus.Properties.Get",
			"string:com.Meego.MainVolume2", "string:CurrentStep")...)
	case len(args) == 2 && args[0] == "set":
		cmd = exec.Command("dbus-send", append(base, "org.freedesktop.DBus.Properties.Set",
			"string:com.Meego.MainVolume2", "string:CurrentStep", "variant:uint32:"+args[1])...)
	default:
		return "", fmt.Errorf("bad volume command")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: userUID, Gid: userGID}}
	cmd.Env = []string{"HOME=" + userHome, "XDG_RUNTIME_DIR=" + runtimeDir}
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return s, err
	}
	if args[0] == "get" {
		f := strings.Fields(s)
		if len(f) == 0 {
			return "", fmt.Errorf("no volume in reply")
		}
		var n uint32
		if _, err := fmt.Sscanf(f[len(f)-1], "%d", &n); err != nil {
			return "", fmt.Errorf("bad volume reply %q", s)
		}
		return fmt.Sprint(n), nil
	}
	return "", nil
}

// Without media playing, the volume keys change the ringtone level of the
// profile (and can switch to the silent profile) instead; save that too.

var savedVolume struct {
	sync.Mutex
	step     string // MainVolume2 step (media)
	profile  string // active profile, e.g. general or silent
	ringtone string // ringing.alert.volume of the general profile
}

func profiled(c *dbus.Conn, method string, args ...interface{}) (string, error) {
	var out interface{}
	call := c.Object("com.nokia.profiled", "/com/nokia/profiled").Call("com.nokia.profiled."+method, 0, args...)
	if call.Err != nil {
		return "", call.Err
	}
	if len(call.Body) > 0 {
		out = call.Body[0]
	}
	return fmt.Sprint(out), nil
}

func saveVolume() {
	step, err := runAsUser("get")
	if err != nil {
		log.Printf("read media volume: %v %s", err, step)
		step = ""
	}
	var prof, ring string
	if c, err := dbus.Connect(busAddr); err == nil {
		prof, _ = profiled(c, "get_profile")
		ring, _ = profiled(c, "get_value", "general", "ringing.alert.volume")
		c.Close()
	}
	savedVolume.Lock()
	savedVolume.step, savedVolume.profile, savedVolume.ringtone = step, prof, ring
	savedVolume.Unlock()
}

func restoreVolume() {
	savedVolume.Lock()
	step, prof, ring := savedVolume.step, savedVolume.profile, savedVolume.ringtone
	// used once: a later dismissal must not bring these old levels back
	savedVolume.step, savedVolume.profile, savedVolume.ringtone = "", "", ""
	savedVolume.Unlock()
	if step == "" && prof == "" && ring == "" {
		return
	}
	// let the system handle the key press first, then put everything back;
	// a second pass catches a late volume change
	for _, wait := range []time.Duration{300 * time.Millisecond, 900 * time.Millisecond} {
		time.Sleep(wait)
		if step != "" {
			if out, err := runAsUser("set", step); err != nil {
				log.Printf("restore media volume: %v %s", err, out)
			}
		}
		if prof != "" || ring != "" {
			if c, err := dbus.Connect(busAddr); err == nil {
				if ring != "" {
					if cur, _ := profiled(c, "get_value", "general", "ringing.alert.volume"); cur != ring {
						profiled(c, "set_value", "general", "ringing.alert.volume", ring)
					}
				}
				if prof != "" {
					if cur, _ := profiled(c, "get_profile"); cur != prof {
						profiled(c, "set_profile", prof)
					}
				}
				c.Close()
			}
		}
	}
	log.Printf("volume restored")
}

func main() {
	log.SetFlags(0)
	if len(os.Args) > 1 && os.Args[1] == "volume" { // manual test: sfalarmkeys volume get
		out, err := runAsUser(os.Args[2:]...)
		fmt.Println(out, err)
		return
	}
	devs := volumeDevices()
	if len(devs) == 0 {
		log.Fatal("no input device with volume keys found")
	}
	log.Printf("sfalarmkeys: volume keys on %s", strings.Join(devs, ", "))
	for _, d := range devs {
		go readKeys(d)
	}
	go func() {
		for {
			log.Printf("%v; retrying in 10s", watchAnswers())
			time.Sleep(10 * time.Second)
		}
	}()
	for {
		if err := watchAlarms(); err != nil {
			log.Printf("%v; retrying in 10s", err)
		}
		time.Sleep(10 * time.Second)
	}
}

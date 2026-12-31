package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Program is everything the race knows about one program. Window titles,
// documents and command lines are never read.
type Program struct {
	Name       string  `json:"name"`
	CPU        float64 `json:"cpu"` // percent of the whole computer, like Task Manager
	MemoryMB   int     `json:"mb"`
	Processes  int     `json:"count"`
	Window     bool    `json:"window"`     // has a window you can see
	Background bool    `json:"background"` // a well-known part of Windows
}

type process struct {
	pid, parent uint32
	created     int64
	busy        int64 // processor time used so far, in 100 ns
	private     int64
	image       string
}

type processKey struct {
	pid     uint32
	created int64
}

// Sampler measures how hard each program works between one call and the next.
type Sampler struct {
	self  uint32
	last  time.Time
	busy  map[processKey]int64
	names map[processKey]string
}

func NewSampler() *Sampler {
	return &Sampler{self: windows.GetCurrentProcessId(), busy: map[processKey]int64{}, names: map[processKey]string{}}
}

func (s *Sampler) Sample() ([]Program, error) {
	now := time.Now()
	list, err := processes()
	if err != nil {
		return nil, err
	}
	visible := windowOwners()
	byPID := make(map[uint32]process, len(list))
	for _, p := range list {
		byPID[p.pid] = p
	}
	elapsed := float64(now.Sub(s.last)) / 100 * float64(runtime.NumCPU())
	first := s.last.IsZero()
	busy, names := make(map[processKey]int64, len(list)), make(map[processKey]string, len(list))
	groups := map[string]*Program{}
	for _, p := range list {
		if p.pid == 0 {
			continue // the idle time counter, not a program
		}
		key := processKey{p.pid, p.created}
		busy[key] = p.busy
		owner := hostOf(p, byPID)
		if owner.pid == s.self {
			continue // the race itself doesn't get a horse
		}
		ownerKey := processKey{owner.pid, owner.created}
		name, known := s.names[ownerKey]
		if !known {
			name = friendlyName(owner.pid, owner.image)
		}
		names[ownerKey] = name
		g := groups[name]
		if g == nil {
			g = &Program{Name: name, Background: background[name]}
			groups[name] = g
		}
		if before, seen := s.busy[key]; seen && !first && elapsed > 0 {
			g.CPU += float64(p.busy-before) / elapsed * 100
		}
		g.MemoryMB += int(p.private >> 20)
		g.Processes++
		g.Window = g.Window || visible[p.pid]
	}
	s.last, s.busy, s.names = now, busy, names
	out := make([]Program, 0, len(groups))
	for _, g := range groups {
		g.CPU = math.Min(100, math.Max(0, g.CPU))
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPU != out[j].CPU {
			return out[i].CPU > out[j].CPU
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// hostOf credits helper processes that many programs share, such as WebView2,
// to the program that started them.
func hostOf(p process, all map[uint32]process) process {
	for range 6 {
		switch strings.ToLower(p.image) {
		case "msedgewebview2.exe", "conhost.exe", "crashpad_handler.exe":
		default:
			return p
		}
		parent, ok := all[p.parent]
		if !ok || parent.created > p.created || parent.pid == p.pid { // the number was reused
			return p
		}
		p = parent
	}
	return p
}

func processes() ([]process, error) {
	size := uint32(1 << 20)
	for range 8 {
		buf := make([]uint64, size/8)
		var need uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, &need)
		if err == windows.STATUS_INFO_LENGTH_MISMATCH {
			size = (max(size, need) + 1<<18) &^ 7
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("list programs: %w", err)
		}
		var out []process
		for at := uintptr(0); ; {
			e := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(unsafe.Pointer(&buf[0]), at))
			out = append(out, process{
				pid: uint32(e.UniqueProcessID), parent: uint32(e.InheritedFromUniqueProcessID),
				created: e.CreateTime, busy: e.UserTime + e.KernelTime,
				private: e.WorkingSetPrivateSize, image: e.ImageName.String(),
			})
			if e.NextEntryOffset == 0 {
				runtime.KeepAlive(buf)
				return out, nil
			}
			at += uintptr(e.NextEntryOffset)
		}
	}
	return nil, fmt.Errorf("list programs: the list keeps growing")
}

var (
	ownersMu  sync.Mutex
	owners    map[uint32]bool
	isCloaked = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	textLen   = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowTextLengthW")
	eachOwner = windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		if !windows.IsWindowVisible(hwnd) {
			return 1
		}
		if n, _, _ := textLen.Call(uintptr(hwnd)); n == 0 { // helper windows have no title
			return 1
		}
		var cloaked uint32 // Windows keeps some closed apps as hidden windows
		isCloaked.Call(uintptr(hwnd), 14, uintptr(unsafe.Pointer(&cloaked)), 4)
		if cloaked != 0 {
			return 1
		}
		var pid uint32
		windows.GetWindowThreadProcessId(hwnd, &pid)
		owners[pid] = true
		return 1
	})
)

func windowOwners() map[uint32]bool {
	ownersMu.Lock()
	defer ownersMu.Unlock()
	owners = map[uint32]bool{}
	windows.EnumWindows(eachOwner, nil)
	return owners
}

// Short names people would shout at a racecourse. The rest use the name their
// maker gave them.
var known = map[string]string{
	"chrome.exe": "Chrome", "msedge.exe": "Edge", "firefox.exe": "Firefox", "brave.exe": "Brave", "opera.exe": "Opera",
	"discord.exe": "Discord", "slack.exe": "Slack", "spotify.exe": "Spotify", "steam.exe": "Steam", "steamwebhelper.exe": "Steam",
	"steamservice.exe": "Steam", "obs64.exe": "OBS", "excel.exe": "Excel", "winword.exe": "Word", "powerpnt.exe": "PowerPoint",
	"outlook.exe": "Outlook", "olk.exe": "Outlook", "ms-teams.exe": "Teams", "zoom.exe": "Zoom", "notepad.exe": "Notepad",
	"calculatorapp.exe": "Calculator", "mspaint.exe": "Paint", "code.exe": "VS Code", "claude.exe": "Claude",
	"photoshop.exe": "Photoshop", "adobe premiere pro.exe": "Premiere Pro", "capcut.exe": "CapCut", "vlc.exe": "VLC",
	"pathofexile.exe": "Path of Exile", "pathofexilesteam.exe": "Path of Exile", "explorer.exe": "File Explorer", "taskmgr.exe": "Task Manager", "systemsettings.exe": "Settings",
	"windowsterminal.exe": "Terminal", "powershell.exe": "PowerShell", "pwsh.exe": "PowerShell", "cmd.exe": "Command Prompt",
	"epicgameslauncher.exe": "Epic Games", "whatsapp.exe": "WhatsApp", "whatsapp.root.exe": "WhatsApp", "telegram.exe": "Telegram",
	"tiworker.exe": "Windows Update", "trustedinstaller.exe": "Windows Update", "mousocoreworker.exe": "Windows Update",
	"usoclient.exe": "Windows Update", "wuauclt.exe": "Windows Update", "wuaucltcore.exe": "Windows Update",
	"msmpeng.exe": "Antivirus", "nissrv.exe": "Antivirus", "mpdefendercoreservice.exe": "Antivirus", "mpcmdrun.exe": "Antivirus",
	"searchindexer.exe": "Windows Search", "searchhost.exe": "Windows Search", "searchprotocolhost.exe": "Windows Search", "searchfilterhost.exe": "Windows Search",
	"onedrive.exe": "OneDrive", "svchost.exe": "Windows Services", "dwm.exe": "Window Manager", "audiodg.exe": "Windows Audio",
	"compattelrunner.exe": "Windows Telemetry", "wmiprvse.exe": "Windows Services", "system": "Windows",
	"registry": "Windows", "memory compression": "Windows", "secure system": "Windows", "smss.exe": "Windows", "csrss.exe": "Windows",
	"wininit.exe": "Windows", "winlogon.exe": "Windows", "services.exe": "Windows", "lsass.exe": "Windows", "lsaiso.exe": "Windows",
	"fontdrvhost.exe": "Windows", "sihost.exe": "Windows", "taskhostw.exe": "Windows", "runtimebroker.exe": "Windows", "dllhost.exe": "Windows",
	"ctfmon.exe": "Windows", "startmenuexperiencehost.exe": "Windows", "shellexperiencehost.exe": "Windows", "textinputhost.exe": "Windows",
	"applicationframehost.exe": "Windows", "shellhost.exe": "Windows", "spoolsv.exe": "Print Spooler",
}

var background = map[string]bool{
	"Windows Update": true, "Antivirus": true, "Windows Search": true, "Windows Services": true, "Window Manager": true,
	"Windows Telemetry": true, "Windows": true, "Windows Audio": true, "Print Spooler": true,
}

func friendlyName(pid uint32, image string) string {
	if name := known[strings.ToLower(image)]; name != "" {
		return name
	}
	if name := tidy(description(pid)); name != "" {
		return name
	}
	name := image
	if strings.EqualFold(filepath.Ext(name), ".exe") {
		name = name[:len(name)-4]
	}
	if name = tidy(name); name == "" {
		return "Mystery program"
	}
	return name
}

// tidy keeps a name short and printable enough for a race card.
func tidy(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '®' || r == '™' {
			return ' '
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > 20 {
		cut := string(r[:20])
		if i := strings.LastIndexByte(cut, ' '); i >= 8 {
			cut = cut[:i]
		}
		name = strings.TrimRight(cut, " -,.(")
	}
	return name
}

// description is the program's own name for itself, from its file.
func description(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	path := make([]uint16, 32768)
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(h, 0, &path[0], &n) != nil {
		return ""
	}
	file := windows.UTF16ToString(path[:n])
	size, err := windows.GetFileVersionInfoSize(file, nil)
	if err != nil || size == 0 {
		return ""
	}
	info := make([]byte, size)
	if windows.GetFileVersionInfo(file, 0, size, unsafe.Pointer(&info[0])) != nil {
		return ""
	}
	var lang *[2]uint16
	var length uint32
	if windows.VerQueryValue(unsafe.Pointer(&info[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&lang), &length) != nil || length < 4 {
		return ""
	}
	var text *uint16
	if windows.VerQueryValue(unsafe.Pointer(&info[0]), fmt.Sprintf(`\StringFileInfo\%04x%04x\FileDescription`, lang[0], lang[1]), unsafe.Pointer(&text), &length) != nil || length == 0 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice(text, length))
}

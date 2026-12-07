package game

// Options are user-configurable presentation settings, edited on the options
// screen. They are deliberately inert to the simulation: Update and Checksum
// never read them, and starting a match does not reset them.
type Options struct {
	MaxFPS     int  // frame-rate cap in Hz; 0 means unlimited (display rate)
	ShowFPS    bool // draw a frames-per-second readout while playing
	Colorblind bool // use the colorblind-safe gameplay palette
	MusicVol   int  // background-music volume, index into VolChoices
	SfxVol     int  // sound-effect volume, index into VolChoices
}

// DefaultOptions returns the out-of-the-box settings: no cap, no readout,
// standard palette, music and effects at full volume.
func DefaultOptions() Options {
	return Options{MusicVol: len(VolChoices) - 1, SfxVol: len(VolChoices) - 1}
}

// Option indices address the rows of the options screen, top to bottom.
const (
	OptMaxFPS = iota
	OptShowFPS
	OptColorblind
	OptMusicVol
	OptSfxVol
	NumOptions
)

// MaxFPSChoices are the selectable frame-rate caps, in cycle order. 0 means
// unlimited: render at the display's refresh rate.
var MaxFPSChoices = []int{0, 30, 60, 120}

// VolChoices are the selectable volume levels, in cycle order: off, low,
// full. The audio layer maps each level to a gain.
var VolChoices = []int{0, 1, 2}

// cycle returns the choice reached by moving cur through choices by dir
// (+1 forward, -1 backward), wrapping at the ends.
func cycle(cur int, choices []int, dir int) int {
	i := 0
	for k, v := range choices {
		if v == cur {
			i = k
			break
		}
	}
	return choices[(i+dir+len(choices))%len(choices)]
}

// Adjust changes option opt by dir (+1 forward, -1 backward), wrapping at
// the ends. Booleans toggle; choice options cycle through their lists.
func (o *Options) Adjust(opt, dir int) {
	switch opt {
	case OptMaxFPS:
		o.MaxFPS = cycle(o.MaxFPS, MaxFPSChoices, dir)
	case OptShowFPS:
		o.ShowFPS = !o.ShowFPS
	case OptColorblind:
		o.Colorblind = !o.Colorblind
	case OptMusicVol:
		o.MusicVol = cycle(o.MusicVol, VolChoices, dir)
	case OptSfxVol:
		o.SfxVol = cycle(o.SfxVol, VolChoices, dir)
	}
}

// ValidMaxFPS reports whether fps is one of the selectable caps. The web
// layer uses it when loading persisted settings.
func ValidMaxFPS(fps int) bool {
	for _, v := range MaxFPSChoices {
		if v == fps {
			return true
		}
	}
	return false
}

// ValidVol reports whether level is one of the selectable volume levels.
func ValidVol(level int) bool {
	for _, v := range VolChoices {
		if v == level {
			return true
		}
	}
	return false
}

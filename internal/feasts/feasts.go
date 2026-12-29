// Package feasts knows the days people celebrate, over cultures and
// countries: when they are, and in which countries most people know them. What
// it says of a country says nothing about a person: that is theirs to say.
package feasts

import (
	"cmp"
	_ "embed"
	"slices"
	"strings"
	"time"
)

// Feast is a time of the year many people look forward to.
type Feast struct {
	Name string
	// first is its first day in a year, zero when there is none. The moon may
	// bring one twice a year.
	first func(year int) []time.Time
	// before and after are the days it shows around the first.
	before, after int
	// where are the countries it is on in by itself.
	where func(country string) bool
}

//go:embed dates.txt
var dates string

//go:embed zones.txt
var zones string

// moving are the first days that follow another calendar.
var moving = func() map[string][]time.Time {
	out := map[string][]time.Time{}
	for f := range lines(dates) {
		for _, d := range f[1:] {
			day, err := time.Parse(time.DateOnly, d)
			if err != nil {
				panic("dates.txt: " + err.Error())
			}
			out[f[0]] = append(out[f[0]], day)
		}
	}
	return out
}()

var countries = func() map[string]string {
	out := map[string]string{}
	for f := range lines(zones) {
		for _, z := range f[1:] {
			out[z] = f[0]
		}
	}
	return out
}()

func lines(s string) func(func([]string) bool) {
	return func(yield func([]string) bool) {
		for l := range strings.Lines(s) {
			if f := strings.Fields(l); len(f) > 1 && f[0] != "#" && !yield(f) {
				return
			}
		}
	}
}

func set(s string) []string { return strings.Fields(s) }

// Countries by what is a holiday, or known to nearly everybody, there.
var (
	muslim   = set("AE AF AL AZ BA BD BH BN DJ DZ EG GM GN ID IQ IR JO KG KM KW KZ LB LY MA ML MR MV MY NE OM PK PS QA SA SD SN SO SY TD TJ TM TN TR UZ XK YE")
	orthodox = set("BG BY CY ET GE GR MD ME MK RO RS RU UA")
	// December 25 is a day like others there, or nearly.
	noChristmas = set("AE AF AZ BD BH BT CN DJ DZ IL IQ IR KG KH KM KP KW KZ LA LY MA MN MR MV NP OM PK PS QA SA SO TH TJ TM TN TR TW UZ VN YE")
	// Christmas on January 7.
	lateChristmas = set("BY EG ET GE ME MK RS RU")
	noEaster      = set("AL BA BN EG GM GN ID IN JO JP KR LB LK ML MM MY NE SD SG SN SY TD")
)

func in(cs []string) func(string) bool {
	return func(c string) bool { return slices.Contains(cs, c) }
}

func everywhere(string) bool { return true }

func christmas(c string) bool {
	return !slices.Contains(noChristmas, c) && !slices.Contains(set("BY ET GE ME MK RS RU"), c)
}

func on(m time.Month, d int) func(int) []time.Time {
	return func(y int) []time.Time { return []time.Time{day(y, m, d)} }
}

func moves(name string) func(int) []time.Time {
	return func(y int) (out []time.Time) {
		for _, d := range moving[name] {
			if d.Year() == y {
				out = append(out, d)
			}
		}
		return out
	}
}

// weekday is the first wd on or after a day.
func weekday(m time.Month, d int, wd time.Weekday) func(int) []time.Time {
	return func(y int) []time.Time {
		t := day(y, m, d)
		return []time.Time{t.AddDate(0, 0, (int(wd-t.Weekday())+7)%7)}
	}
}

func fromEaster(easter func(int) time.Time, days int) func(int) []time.Time {
	return func(y int) []time.Time { return []time.Time{easter(y).AddDate(0, 0, days)} }
}

// All are the feasts, as they come in a year.
var All = []Feast{
	{"new-year", on(time.January, 1), 0, 2, everywhere},
	{"christmas-orthodox", on(time.January, 7), 2, 1, in(lateChristmas)},
	{"lunar-new-year", moves("lunar-new-year"), 1, 6, in(set("BN CN HK ID KR MO MY PH SG TW VN"))},
	{"carnival", fromEaster(easter, -52), 0, 5, in(set("AT AR BE BO BR CO DE EC ES FR HR IT LI LU MT NL PA PT TT UY VE"))},
	{"holi", moves("holi"), 1, 0, in(set("FJ GY IN MU NP SR TT"))},
	{"nowruz", moves("nowruz"), 1, 3, in(set("AF AZ IR KG KZ TJ TM UZ"))},
	{"easter", fromEaster(easter, 0), 7, 1, func(c string) bool {
		return christmas(c) && !slices.Contains(orthodox, c) && !slices.Contains(noEaster, c)
	}},
	{"easter-orthodox", fromEaster(julianEaster, 0), 7, 1, in(append(set("EG"), orthodox...))},
	{"songkran", on(time.April, 13), 0, 2, in(set("KH LA MM TH"))},
	{"midsummer", weekday(time.June, 19, time.Friday), 0, 1, in(set("AX DK EE FI LT LV NO SE"))},
	{"eid-al-fitr", moves("eid-al-fitr"), 0, 2, in(append(set("IN LK PH SG"), muslim...))},
	{"eid-al-adha", moves("eid-al-adha"), 0, 3, in(append(set("IN LK PH SG"), muslim...))},
	{"rosh-hashanah", moves("rosh-hashanah"), 1, 1, in(set("IL"))},
	{"mid-autumn", moves("mid-autumn"), 1, 1, in(set("CN HK KR MO SG TW VN"))},
	{"diwali", moves("diwali"), 2, 2, in(set("FJ GY IN LK MU MY NP SG SR TT"))},
	{"halloween", on(time.October, 31), 6, 0, in(set("AT AU CA CH DE GB IE JP LI NL NZ PR US"))},
	{"day-of-the-dead", on(time.November, 1), 0, 1, in(set("GT MX"))},
	{"thanksgiving", weekday(time.November, 22, time.Thursday), 2, 1, in(set("PR US"))},
	{"hanukkah", moves("hanukkah"), 1, 7, in(set("IL"))},
	{"christmas", on(time.December, 25), 19, 1, christmas},
}

// Named is the feast of a name.
func Named(name string) (Feast, bool) {
	if i := slices.IndexFunc(All, func(f Feast) bool { return f.Name == name }); i >= 0 {
		return All[i], true
	}
	return Feast{}, false
}

// On tells whether it shows on the day of t, where t is.
func (f Feast) On(t time.Time) bool {
	d := day(t.Year(), t.Month(), t.Day())
	for y := d.Year() - 1; y <= d.Year()+1; y++ { // days before January are of the year before
		for _, first := range f.first(y) {
			if !d.Before(first.AddDate(0, 0, -f.before)) && !d.After(first.AddDate(0, 0, f.after)) {
				return true
			}
		}
	}
	return false
}

// In tells whether it is on by itself in a time zone. A zone without a
// country, such as UTC, gets what a German one does.
func (f Feast) In(zone string) bool { return f.where(cmp.Or(Country(zone), "DE")) }

// Country is the ISO code of the country a time zone is in, empty for one
// without, such as UTC.
func Country(zone string) string { return countries[zone] }

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// easter is Easter Sunday in the West (the Gregorian computus of Meeus).
func easter(y int) time.Time {
	a, b, c := y%19, y/100, y%100
	h := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	l := (32 + 2*(b%4) + 2*(c/4) - h - c%4) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return day(y, time.Month(n/31), n%31+1)
}

// julianEaster is Easter Sunday of the Orthodox churches (Meeus), in our
// calendar, which is 13 days on until 2099.
func julianEaster(y int) time.Time {
	d := (19*(y%19) + 15) % 30
	e := (2*(y%4) + 4*(y%7) - d + 34) % 7
	n := d + e + 114
	return day(y, time.Month(n/31), n%31+1).AddDate(0, 0, 13)
}

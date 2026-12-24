package appdata

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// maxText is the most text taken from one file: what its entries hold.
const maxText = partBytes * maxParts

var plainFiles = map[string]bool{".txt": true, ".md": true, ".markdown": true, ".rst": true, ".org": true, ".adoc": true, ".asciidoc": true, ".csv": true, ".tsv": true,
	".tex": true, ".rtf": false, ".ics": true, ".vcf": true, ".srt": true, ".vtt": true, ".eml": true}

// readable tells whether a file's name says that it is a document.
func readable(name string) bool {
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".pdf", ".docx", ".pptx", ".xlsx", ".odt", ".ods", ".odp", ".html", ".htm":
		return true
	default:
		return plainFiles[ext]
	}
}

var errNoText = errors.New("no text in it")

// Text is what a document says: its words, without how it looks.
func Text(name string, f io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxFile {
		return "", fmt.Errorf("more than %d MB", maxFile>>20)
	}
	var text string
	switch ext := strings.ToLower(path.Ext(name)); {
	case bytes.HasPrefix(raw, []byte("%PDF")):
		text, err = pdfText(raw)
	case bytes.HasPrefix(raw, []byte("PK\x03\x04")):
		text, err = officeText(raw)
	case ext == ".html" || ext == ".htm":
		text = plain(string(raw))
	case plainFiles[ext]:
		text = string(raw)
		if !utf8.Valid(raw) {
			text = latin(raw)
		}
		if isCard(text) {
			text = card(text)
		}
	default:
		return "", errNoText
	}
	if text = tidy(text); err == nil && text == "" {
		err = errNoText
	}
	return text, err
}

// latin reads text of the time before UTF-8: UTF-16 with its mark, else
// what Windows wrote in Western Europe.
func latin(raw []byte) string {
	if len(raw) > 2 && (raw[0] == 0xff && raw[1] == 0xfe || raw[0] == 0xfe && raw[1] == 0xff) {
		var out strings.Builder
		for i := 2; i+1 < len(raw); i += 2 {
			c := rune(raw[i]) | rune(raw[i+1])<<8
			if raw[0] == 0xfe {
				c = rune(raw[i+1]) | rune(raw[i])<<8
			}
			out.WriteRune(c)
		}
		return out.String()
	}
	out := make([]rune, len(raw))
	for i, b := range raw {
		if out[i] = rune(b); b == 0x80 {
			out[i] = '€'
		}
	}
	return string(out)
}

var ownEncoding = regexp.MustCompile(`/Encoding(\s*<<|\s+\d+ \d+ R)`)

// namedLetters has the library read a font's letters by what the font says
// they are (/ToUnicode), not by its own numbers for them, which it takes
// first: PDFs a browser printed with a web font say nothing otherwise.
// ponytail: only fonts written in the open, not those in an object stream.
func namedLetters(raw []byte) {
	mark := []byte("/ToUnicode")
	for at := 0; ; {
		i := bytes.Index(raw[at:], mark)
		if i < 0 {
			return
		}
		i += at
		at = i + len(mark)
		from := max(bytes.LastIndex(raw[:i], []byte(" obj")), i-1<<16, 0)
		to := bytes.Index(raw[i:min(len(raw), i+1<<16)], []byte("endobj"))
		if to < 0 {
			continue
		}
		for _, m := range ownEncoding.FindAllIndex(raw[from:i+to], -1) {
			raw[from+m[0]+1] = 'X' // the same length: a PDF counts its bytes
		}
	}
}

// placed joins a page's letters by where they stand: a PDF may name neither
// its spaces nor its lines. Where it does not say how wide a letter is, a
// run of letters stands at its start, and how wide it is, is a guess.
func placed(letters []pdf.Text) string {
	var out strings.Builder
	run := 0.0
	for i, t := range letters {
		if t.S != "" && t.S[0] < ' ' {
			// A letter without a name of its own: the space, as a rule.
			letters[i].S, t.S = " ", " "
		}
		if i > 0 {
			last := letters[i-1]
			size := max(last.FontSize, t.FontSize, 1)
			gap, up := (t.X-last.X-last.W)/size, (t.Y-last.Y)/size
			if last.W == 0 {
				run += roughWidth(last.S)
			}
			space := gap > 0.21 || gap < -2
			if gap > 0.45 || gap < -0.45 || up != 0 {
				// Not moved within the run: placed anew, right behind it?
				if gap > run*0.6 && gap < run+0.21 {
					space = false
				}
				run = 0
			}
			switch {
			case up < -1.9:
				out.WriteString("\n\n")
			case up > 0.6 || up < -0.6:
				out.WriteByte('\n')
			case space && last.S != " " && t.S != " ":
				out.WriteByte(' ')
			}
		}
		out.WriteString(t.S)
	}
	return out.String()
}

// roughWidth is about how wide a letter is, in parts of the font's size.
func roughWidth(s string) float64 {
	switch {
	case strings.ContainsAny(s, "WMwm@—…%"):
		return 0.85
	case strings.ContainsAny(s, "ijltfrI.,:;'|!()[]- "):
		return 0.3
	case strings.ToUpper(s) == s && strings.ToLower(s) != s:
		return 0.67
	}
	return 0.5
}

var leaders = regexp.MustCompile(`(\s?\.){5,}\s?`)

// tidy drops what no one reads: control characters, spaces at the ends of
// lines, more than one empty line.
func tidy(s string) string {
	var out strings.Builder
	empty := 0
	for line := range strings.Lines(s) {
		line = strings.TrimRightFunc(strings.Map(func(r rune) rune {
			if r == utf8.RuneError || unicode.IsControl(r) && r != '\t' {
				return -1
			}
			return r
		}, leaders.ReplaceAllString(line, " ... ")), unicode.IsSpace)
		if line == "" {
			empty++
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n"[:min(empty, 1)+1])
		}
		if empty = 0; out.Len() > maxText {
			break
		}
		out.WriteString(line)
	}
	return out.String()
}

func pdfText(raw []byte) (text string, err error) {
	// The library panics on some broken files.
	defer func() {
		if p := recover(); p != nil {
			text, err = "", fmt.Errorf("a broken PDF: %v", p)
		}
	}()
	namedLetters(raw)
	doc, err := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for i := 1; i <= doc.NumPage() && out.Len() < maxText; i++ {
		if p := doc.Page(i); !p.V.IsNull() {
			out.WriteString(placed(p.Content().Text) + "\n\n")
		}
	}
	text = out.String()
	if strings.TrimSpace(text) == "" {
		return "", errors.New("a PDF of pictures, such as a scan")
	}
	if !legible(text) {
		return "", errors.New("a PDF whose letters are not named")
	}
	return text, nil
}

// legible tells words from the codes of a font: words have vowels and end.
func legible(s string) bool {
	words, good := 0, 0
	for _, w := range strings.Fields(s) {
		letters, latinLetters, vowels := 0, 0, 0
		for _, c := range strings.ToLower(w) {
			if unicode.IsLetter(c) {
				letters++
			}
			if c >= 'a' && c <= 'z' || c >= 0xe0 && c < 0x180 {
				latinLetters++
			}
			if strings.ContainsRune("aeiouyäöüáéíóúàèìòùâêîôûåæøœëïãõ", c) {
				vowels++
			}
		}
		if letters < 3 {
			continue
		}
		if words++; (vowels > 0 || latinLetters == 0) && letters <= 30 {
			good++
		}
	}
	return words == 0 || good*10 >= words*7
}

// officeText reads Word, Excel, PowerPoint and OpenDocument files: a zip of
// XML each.
func officeText(raw []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	files := map[string]*zip.File{}
	var slides []string
	for _, f := range z.File {
		files[f.Name] = f
		if ok, _ := path.Match("ppt/slides/slide*.xml", f.Name); ok {
			slides = append(slides, f.Name)
		}
	}
	each := func(name string, f func(d *xml.Decoder) error) error {
		zf := files[name]
		if zf == nil {
			return fmt.Errorf("no %s in it", name)
		}
		body, err := zf.Open()
		if err != nil {
			return err
		}
		defer func() { _ = body.Close() }()
		// A small file may unpack to more than there is memory for.
		err = f(xml.NewDecoder(io.LimitReader(body, 200<<20)))
		if errors.Is(err, io.EOF) || errors.Is(err, errEnough) {
			return nil
		}
		return err
	}
	switch {
	case files["word/document.xml"] != nil:
		var out strings.Builder
		err = each("word/document.xml", func(d *xml.Decoder) error { return paragraphs(d, &out) })
		return out.String(), err
	case len(slides) > 0:
		slices.SortFunc(slides, func(a, b string) int { return number(a) - number(b) })
		var out strings.Builder
		for _, s := range slides {
			if err := each(s, func(d *xml.Decoder) error { return paragraphs(d, &out) }); err != nil {
				return "", err
			}
			out.WriteString("\n\n")
		}
		return out.String(), nil
	case files["xl/workbook.xml"] != nil:
		return sheets(files, each)
	case files["content.xml"] != nil:
		var out strings.Builder
		err = each("content.xml", func(d *xml.Decoder) error { return paragraphs(d, &out) })
		return out.String(), err
	}
	return "", errNoText
}

func number(name string) int {
	n, _ := strconv.Atoi(strings.TrimFunc(path.Base(name), func(r rune) bool { return r < '0' || r > '9' }))
	return n
}

// paragraphs writes the text of a Word file, a slide or an OpenDocument
// file: a line for each paragraph, a table's cells beside each other.
func paragraphs(d *xml.Decoder, out *strings.Builder) error {
	inText, cells, odf := 0, 0, false
	for out.Len() < maxText {
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch v := t.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "document-content":
				odf = true
			case "t":
				inText++
			case "p", "h":
				if odf {
					inText++
				}
			case "tab", "s":
				out.WriteByte(' ')
			case "br", "line-break":
				out.WriteByte('\n')
			case "tc", "table-cell":
				cells++
			case "annotation", "tracked-changes", "delText", "instrText":
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "t":
				inText--
			case "p", "h":
				if odf {
					inText--
				}
				if cells > 0 {
					out.WriteByte(' ')
				} else {
					out.WriteByte('\n')
				}
			case "tc", "table-cell":
				cells--
				out.WriteString("| ")
			case "tr", "table-row":
				out.WriteByte('\n')
			}
		case xml.CharData:
			if inText > 0 {
				out.Write(v)
			}
		}
	}
	return errEnough
}

// sheets writes an Excel file as lines of cells.
func sheets(files map[string]*zip.File, each func(string, func(*xml.Decoder) error) error) (string, error) {
	var shared []string
	if files["xl/sharedStrings.xml"] != nil {
		size := 0
		if err := each("xl/sharedStrings.xml", func(d *xml.Decoder) error {
			for {
				t, err := d.Token()
				if err != nil {
					return err
				}
				if s, ok := t.(xml.StartElement); ok && s.Name.Local == "si" {
					var si struct {
						T string `xml:"t"`
						R []struct {
							T string `xml:"t"`
						} `xml:"r"`
					}
					if err := d.DecodeElement(&si, &s); err != nil {
						return err
					}
					for _, r := range si.R {
						si.T += r.T
					}
					if size += len(si.T); size > 50<<20 {
						return errEnough
					}
					shared = append(shared, si.T)
				}
			}
		}); err != nil {
			return "", err
		}
	}
	var names []string
	for n := range files {
		if ok, _ := path.Match("xl/worksheets/sheet*.xml", n); ok {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return number(a) - number(b) })
	var out strings.Builder
	for _, n := range names {
		if err := each(n, func(d *xml.Decoder) error {
			for out.Len() < maxText {
				t, err := d.Token()
				if err != nil {
					return err
				}
				s, ok := t.(xml.StartElement)
				if !ok || s.Name.Local != "row" {
					continue
				}
				var row struct {
					C []struct {
						T  string `xml:"t,attr"`
						V  string `xml:"v"`
						Is string `xml:"is>t"`
					} `xml:"c"`
				}
				if err := d.DecodeElement(&row, &s); err != nil {
					return err
				}
				var cells []string
				for _, c := range row.C {
					v := c.V + c.Is
					if i, err := strconv.Atoi(c.V); c.T == "s" && err == nil && i >= 0 && i < len(shared) {
						v = shared[i]
					}
					cells = append(cells, strings.TrimSpace(v))
				}
				if line := strings.Trim(strings.Join(cells, " | "), " |"); line != "" {
					out.WriteString(line + "\n")
				}
			}
			return errEnough
		}); err != nil {
			return "", err
		}
		out.WriteString("\n")
	}
	return out.String(), nil
}

package driver

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// A minimal PDF object model: enough to read the browser's classic
// cross-reference PDFs and append an incremental update. Anything outside
// that shape (cross-reference streams, object streams, encryption) is
// refused.

type (
	pdfName   string
	pdfString struct {
		raw []byte // the literal or hex token as written, delimiters included
	}
	pdfRef   struct{ num, gen int }
	pdfReal  string // as written
	pdfArray []any
	pdfDict  struct {
		keys []string
		vals map[string]any
	}
	pdfStream struct {
		dict *pdfDict
		raw  []byte // the stream data exactly as stored
	}
	pdfKeyword string
)

func newDict() *pdfDict { return &pdfDict{vals: map[string]any{}} }

func (d *pdfDict) get(k string) (any, bool) {
	v, ok := d.vals[k]
	return v, ok
}

func (d *pdfDict) set(k string, v any) {
	if _, ok := d.vals[k]; !ok {
		d.keys = append(d.keys, k)
	}
	d.vals[k] = v
}

func (d *pdfDict) del(k string) {
	if _, ok := d.vals[k]; !ok {
		return
	}
	delete(d.vals, k)
	for i, key := range d.keys {
		if key == k {
			d.keys = append(d.keys[:i], d.keys[i+1:]...)
			break
		}
	}
}

type lexer struct {
	b []byte
	i int
}

func isWhite(c byte) bool {
	return c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}
func isDelim(c byte) bool { return strings.IndexByte("()<>[]{}/%", c) >= 0 }

func (l *lexer) skip() {
	for l.i < len(l.b) {
		c := l.b[l.i]
		if isWhite(c) {
			l.i++
		} else if c == '%' {
			for l.i < len(l.b) && l.b[l.i] != '\n' && l.b[l.i] != '\r' {
				l.i++
			}
		} else {
			return
		}
	}
}

// object parses one object at the current position.
func (l *lexer) object() (any, error) {
	l.skip()
	if l.i >= len(l.b) {
		return nil, fmt.Errorf("unexpected end of PDF data")
	}
	c := l.b[l.i]
	switch {
	case c == '/':
		j := l.i + 1
		for j < len(l.b) && !isWhite(l.b[j]) && !isDelim(l.b[j]) {
			j++
		}
		n := pdfName(l.b[l.i+1 : j])
		l.i = j
		return n, nil
	case c == '(':
		depth, j := 0, l.i
		for ; j < len(l.b); j++ {
			switch l.b[j] {
			case '\\':
				j++
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				break
			}
		}
		if j >= len(l.b) {
			return nil, fmt.Errorf("unterminated string")
		}
		s := pdfString{raw: l.b[l.i : j+1]}
		l.i = j + 1
		return s, nil
	case c == '<' && l.i+1 < len(l.b) && l.b[l.i+1] == '<':
		l.i += 2
		d := newDict()
		for {
			l.skip()
			if l.i+1 < len(l.b) && l.b[l.i] == '>' && l.b[l.i+1] == '>' {
				l.i += 2
				return d, nil
			}
			k, err := l.object()
			if err != nil {
				return nil, err
			}
			name, ok := k.(pdfName)
			if !ok {
				return nil, fmt.Errorf("dictionary key is not a name")
			}
			v, err := l.object()
			if err != nil {
				return nil, err
			}
			d.set(string(name), v)
		}
	case c == '<':
		j := bytes.IndexByte(l.b[l.i:], '>')
		if j < 0 {
			return nil, fmt.Errorf("unterminated hex string")
		}
		s := pdfString{raw: l.b[l.i : l.i+j+1]}
		l.i += j + 1
		return s, nil
	case c == '[':
		l.i++
		var a pdfArray
		for {
			l.skip()
			if l.i < len(l.b) && l.b[l.i] == ']' {
				l.i++
				return a, nil
			}
			v, err := l.object()
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
	default:
		j := l.i
		for j < len(l.b) && !isWhite(l.b[j]) && !isDelim(l.b[j]) {
			j++
		}
		tok := string(l.b[l.i:j])
		if tok == "" {
			return nil, fmt.Errorf("unexpected character %q", c)
		}
		l.i = j
		if n, err := strconv.Atoi(tok); err == nil {
			// An integer may start "num gen R".
			save := l.i
			l.skip()
			k := l.i
			for k < len(l.b) && l.b[k] >= '0' && l.b[k] <= '9' {
				k++
			}
			if k > l.i {
				gen, _ := strconv.Atoi(string(l.b[l.i:k]))
				m := k
				for m < len(l.b) && isWhite(l.b[m]) {
					m++
				}
				if m < len(l.b) && l.b[m] == 'R' && (m+1 == len(l.b) || isWhite(l.b[m+1]) || isDelim(l.b[m+1])) {
					l.i = m + 1
					return pdfRef{n, gen}, nil
				}
			}
			l.i = save
			return n, nil
		}
		if _, err := strconv.ParseFloat(tok, 64); err == nil {
			return pdfReal(tok), nil
		}
		switch tok {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		}
		return pdfKeyword(tok), nil
	}
}

// document is a parsed PDF: its bytes, cross-reference offsets and trailer.
type document struct {
	data      []byte
	offsets   map[int]int
	trailer   *pdfDict
	startXref int
	version   int // 14 for %PDF-1.4
	cache     map[int]any
}

func parseDocument(data []byte) (*document, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-1.")) || len(data) < 9 {
		return nil, fmt.Errorf("not a PDF file")
	}
	d := &document{data: data, offsets: map[int]int{}, cache: map[int]any{}}
	d.version = 10 + int(data[7]-'0')
	tail := data
	if len(tail) > 2048 {
		tail = tail[len(tail)-2048:]
	}
	at := bytes.LastIndex(tail, []byte("startxref"))
	if at < 0 {
		return nil, fmt.Errorf("no startxref")
	}
	l := &lexer{b: tail, i: at + len("startxref")}
	v, err := l.object()
	if err != nil {
		return nil, err
	}
	start, ok := v.(int)
	if !ok {
		return nil, fmt.Errorf("bad startxref")
	}
	d.startXref = start
	seen := map[int]bool{}
	for offset := start; ; {
		if seen[offset] {
			return nil, fmt.Errorf("cross-reference loop")
		}
		seen[offset] = true
		trailer, err := d.readXref(offset)
		if err != nil {
			return nil, err
		}
		if d.trailer == nil {
			d.trailer = trailer
		}
		prev, ok := trailer.get("Prev")
		if !ok {
			break
		}
		if offset, ok = prev.(int); !ok {
			return nil, fmt.Errorf("bad /Prev")
		}
	}
	if _, enc := d.trailer.get("Encrypt"); enc {
		return nil, fmt.Errorf("encrypted PDFs are not supported")
	}
	return d, nil
}

// readXref reads one classic cross-reference section and its trailer.
// Earlier sections never override entries of later ones.
func (d *document) readXref(offset int) (*pdfDict, error) {
	if offset < 0 || offset >= len(d.data) || !bytes.HasPrefix(d.data[offset:], []byte("xref")) {
		return nil, fmt.Errorf("cross-reference streams are not supported")
	}
	l := &lexer{b: d.data, i: offset + 4}
	for {
		l.skip()
		if bytes.HasPrefix(d.data[l.i:], []byte("trailer")) {
			l.i += len("trailer")
			v, err := l.object()
			if err != nil {
				return nil, err
			}
			t, ok := v.(*pdfDict)
			if !ok {
				return nil, fmt.Errorf("bad trailer")
			}
			return t, nil
		}
		a, err := l.object()
		if err != nil {
			return nil, err
		}
		b, err := l.object()
		if err != nil {
			return nil, err
		}
		first, ok1 := a.(int)
		count, ok2 := b.(int)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("bad cross-reference subsection")
		}
		for k := 0; k < count; k++ {
			l.skip()
			if l.i+18 > len(d.data) {
				return nil, fmt.Errorf("truncated cross-reference table")
			}
			entry := string(d.data[l.i : l.i+18])
			l.i += 18
			fields := strings.Fields(entry)
			if len(fields) != 3 {
				return nil, fmt.Errorf("bad cross-reference entry %q", entry)
			}
			off, err := strconv.Atoi(fields[0])
			if err != nil {
				return nil, err
			}
			if _, exists := d.offsets[first+k]; !exists && fields[2] == "n" {
				d.offsets[first+k] = off
			}
			if _, exists := d.offsets[first+k]; !exists && fields[2] == "f" {
				d.offsets[first+k] = -1
			}
		}
	}
}

// resolve returns the object a reference points to (one level).
func (d *document) resolve(v any) (any, error) {
	r, ok := v.(pdfRef)
	if !ok {
		return v, nil
	}
	if o, ok := d.cache[r.num]; ok {
		return o, nil
	}
	off, ok := d.offsets[r.num]
	if !ok || off < 0 {
		return nil, fmt.Errorf("object %d is not in the cross-reference table", r.num)
	}
	l := &lexer{b: d.data, i: off}
	for _, want := range []string{strconv.Itoa(r.num), strconv.Itoa(r.gen), "obj"} {
		l.skip()
		if !bytes.HasPrefix(d.data[l.i:], []byte(want)) {
			return nil, fmt.Errorf("object %d: header not found", r.num)
		}
		l.i += len(want)
	}
	o, err := l.object()
	if err != nil {
		return nil, fmt.Errorf("object %d: %w", r.num, err)
	}
	l.skip()
	if bytes.HasPrefix(d.data[l.i:], []byte("stream")) {
		dict, ok := o.(*pdfDict)
		if !ok {
			return nil, fmt.Errorf("object %d: stream without a dictionary", r.num)
		}
		start := l.i + len("stream")
		if bytes.HasPrefix(d.data[start:], []byte("\r\n")) {
			start += 2
		} else if start < len(d.data) && d.data[start] == '\n' {
			start++
		} else {
			return nil, fmt.Errorf("object %d: stream keyword without end of line", r.num)
		}
		lv, err := d.resolve(dict.vals["Length"])
		if err != nil {
			return nil, fmt.Errorf("object %d: %w", r.num, err)
		}
		n, ok := lv.(int)
		if !ok || n < 0 || start+n > len(d.data) {
			return nil, fmt.Errorf("object %d: bad stream length", r.num)
		}
		rest := bytes.TrimLeft(d.data[start+n:min(start+n+16, len(d.data))], "\r\n ")
		if !bytes.HasPrefix(rest, []byte("endstream")) {
			return nil, fmt.Errorf("object %d: stream length does not reach endstream", r.num)
		}
		o = pdfStream{dict: dict, raw: d.data[start : start+n]}
	}
	d.cache[r.num] = o
	return o, nil
}

func (d *document) dict(v any) (*pdfDict, error) {
	o, err := d.resolve(v)
	if err != nil {
		return nil, err
	}
	dict, ok := o.(*pdfDict)
	if !ok {
		return nil, fmt.Errorf("expected a dictionary")
	}
	return dict, nil
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case pdfReal:
		f, err := strconv.ParseFloat(string(n), 64)
		return f, err == nil
	}
	return 0, false
}

// serialize writes an object in PDF syntax.
func serialize(buf *bytes.Buffer, v any) {
	switch o := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		buf.WriteString(strconv.FormatBool(o))
	case int:
		buf.WriteString(strconv.Itoa(o))
	case float64:
		buf.WriteString(formatReal(o))
	case real32:
		buf.WriteString(mupdfReal(float64(o)))
	case pdfReal:
		buf.WriteString(string(o))
	case pdfName:
		buf.WriteByte('/')
		buf.WriteString(string(o))
	case pdfString:
		buf.Write(o.raw)
	case pdfRef:
		fmt.Fprintf(buf, "%d %d R", o.num, o.gen)
	case pdfArray:
		buf.WriteByte('[')
		for i, e := range o {
			if i > 0 {
				buf.WriteByte(' ')
			}
			serialize(buf, e)
		}
		buf.WriteByte(']')
	case *pdfDict:
		buf.WriteString("<<")
		for _, k := range o.keys {
			buf.WriteByte('/')
			buf.WriteString(k)
			buf.WriteByte(' ')
			serialize(buf, o.vals[k])
		}
		buf.WriteString(">>")
	case pdfKeyword:
		buf.WriteString(string(o))
	case pdfStream:
		serialize(buf, o.dict)
		buf.WriteString("\nstream\n")
		buf.Write(o.raw)
		buf.WriteString("\nendstream")
	default:
		panic(fmt.Sprintf("cannot serialize %T", v))
	}
}

// real32 is a number stored the way mupdf stores PDF reals (single
// precision), written with the shortest digits that read back to that value.
type real32 float64

func formatReal(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	return s
}

// textString encodes a PDF text string: literal for printable ASCII,
// UTF-16BE with a byte order mark otherwise.
func textString(s string) pdfString {
	ascii := true
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			ascii = false
			break
		}
	}
	if ascii {
		var b bytes.Buffer
		b.WriteByte('(')
		for i := 0; i < len(s); i++ {
			if s[i] == '(' || s[i] == ')' || s[i] == '\\' {
				b.WriteByte('\\')
			}
			b.WriteByte(s[i])
		}
		b.WriteByte(')')
		return pdfString{raw: b.Bytes()}
	}
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, r := range s {
		if r > 0xffff {
			r -= 0x10000
			fmt.Fprintf(&b, "%04X%04X", 0xd800+(r>>10), 0xdc00+(r&0x3ff))
			continue
		}
		fmt.Fprintf(&b, "%04X", r)
	}
	b.WriteByte('>')
	return pdfString{raw: []byte(b.String())}
}

// update collects changed and new objects and appends them.
type update struct {
	doc     *document
	objects map[int]any
	next    int
}

func (d *document) newUpdate() (*update, error) {
	size, ok := d.trailer.get("Size")
	n, ok2 := size.(int)
	if !ok || !ok2 {
		return nil, fmt.Errorf("trailer has no /Size")
	}
	return &update{doc: d, objects: map[int]any{}, next: n}, nil
}

func (u *update) put(num int, v any) { u.objects[num] = v }

func (u *update) add(v any) pdfRef {
	num := u.next
	u.next++
	u.objects[num] = v
	return pdfRef{num, 0}
}

// bytes appends the update: objects, a cross-reference section and a
// trailer that points back to the previous one.
func (u *update) bytes() []byte {
	var buf bytes.Buffer
	buf.Write(u.doc.data)
	if !bytes.HasSuffix(u.doc.data, []byte("\n")) {
		buf.WriteByte('\n')
	}
	nums := make([]int, 0, len(u.objects))
	for n := range u.objects {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	offsets := map[int]int{}
	for _, n := range nums {
		offsets[n] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", n)
		serialize(&buf, u.objects[n])
		buf.WriteString("\nendobj\n")
	}
	xref := buf.Len()
	buf.WriteString("xref\n")
	for i := 0; i < len(nums); {
		j := i
		for j+1 < len(nums) && nums[j+1] == nums[j]+1 {
			j++
		}
		fmt.Fprintf(&buf, "%d %d\n", nums[i], j-i+1)
		for k := i; k <= j; k++ {
			fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[nums[k]])
		}
		i = j + 1
	}
	t := newDict()
	for _, k := range u.doc.trailer.keys {
		if k != "Prev" && k != "XRefStm" {
			t.set(k, u.doc.trailer.vals[k])
		}
	}
	t.set("Size", u.next)
	t.set("Prev", u.doc.startXref)
	buf.WriteString("trailer\n")
	serialize(&buf, t)
	fmt.Fprintf(&buf, "\nstartxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes()
}

// mupdfValues rewrites every real number in a value the way mupdf stores it.
func mupdfValues(v any) any {
	switch o := v.(type) {
	case pdfReal:
		f, ok := number(o)
		if !ok {
			return o
		}
		return pdfReal(mupdfReal(f))
	case float64:
		return pdfReal(mupdfReal(o))
	case real32:
		return pdfReal(mupdfReal(float64(o)))
	case pdfArray:
		out := make(pdfArray, len(o))
		for i, e := range o {
			out[i] = mupdfValues(e)
		}
		return out
	case *pdfDict:
		out := newDict()
		for _, k := range o.keys {
			out.set(k, mupdfValues(o.vals[k]))
		}
		return out
	case pdfStream:
		return pdfStream{dict: mupdfValues(o.dict).(*pdfDict), raw: o.raw}
	}
	return v
}

// rewrite writes the whole document anew, as the CLI's mupdf save does:
// every object (changed ones from the update), every real number in mupdf's
// form, one cross-reference table. Stream data is copied unchanged.
func (u *update) rewrite() ([]byte, error) {
	d := u.doc
	var buf bytes.Buffer
	header := d.data
	if i := bytes.IndexByte(header, '\n'); i > 0 {
		header = header[:i+1]
	}
	buf.Write(header)
	buf.WriteString("%\xe2\xe3\xcf\xd3\n")
	offsets := map[int]int{}
	size := u.next
	for num := 1; num < size; num++ {
		v, changed := u.objects[num]
		if !changed {
			off, ok := d.offsets[num]
			if !ok || off < 0 {
				continue
			}
			var err error
			if v, err = d.resolve(pdfRef{num, 0}); err != nil {
				return nil, err
			}
		}
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", num)
		serialize(&buf, mupdfValues(v))
		buf.WriteString("\nendobj\n")
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", size)
	for num := 1; num < size; num++ {
		if off, ok := offsets[num]; ok {
			fmt.Fprintf(&buf, "%010d 00000 n \n", off)
		} else {
			buf.WriteString("0000000000 00000 f \n")
		}
	}
	t := newDict()
	t.set("Size", size)
	for _, k := range []string{"Root", "Info", "ID"} {
		if v, ok := d.trailer.vals[k]; ok {
			t.set(k, v)
		}
	}
	buf.WriteString("trailer\n")
	serialize(&buf, t)
	fmt.Fprintf(&buf, "\nstartxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes(), nil
}

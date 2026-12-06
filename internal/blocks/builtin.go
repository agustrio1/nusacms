package blocks

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
)

var (
	uuidRe    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	langRe    = regexp.MustCompile(`^[a-z0-9+#.-]{0,20}$`)
	ytIDRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoIDRe = regexp.MustCompile(`^[0-9]{5,12}$`)
)

func builtinTypes() []BlockType {
	return []BlockType{
		Func{TypeName: "paragraph", NormalizeFn: normParagraph, RenderFn: renderParagraph, TextFn: textParagraph},
		Func{TypeName: "heading", NormalizeFn: normHeading, RenderFn: renderHeading, TextFn: textHeading},
		Func{TypeName: "image", NormalizeFn: normImage, RenderFn: renderImage, MediaFn: mediaImage},
		Func{TypeName: "gallery", NormalizeFn: normGallery, RenderFn: renderGallery, MediaFn: mediaGallery},
		Func{TypeName: "quote", NormalizeFn: normQuote, RenderFn: renderQuote, TextFn: textQuote},
		Func{TypeName: "list", NormalizeFn: normList, RenderFn: renderList, TextFn: textList},
		TableType(),
		Func{TypeName: "code", NormalizeFn: normCode, RenderFn: renderCode},
		Func{TypeName: "separator", NormalizeFn: normSeparator, RenderFn: renderSeparator},
		Func{TypeName: "button", NormalizeFn: normButton, RenderFn: renderButton},
		Func{TypeName: "video", NormalizeFn: normVideo, RenderFn: renderVideo},
		Func{TypeName: "html", NormalizeFn: normHTML, RenderFn: renderHTML, TextFn: textHTML},
		Func{TypeName: "columns", NormalizeFn: normColumns, RenderFn: renderColumns, TextFn: textColumns, MediaFn: mediaColumns},
		Func{TypeName: "spacer", NormalizeFn: normSpacer, RenderFn: renderSpacer},
	}
}

func alignClass(a string) string {
	if a == "" {
		return ""
	}
	return " nusa-align-" + a
}

// validateURL menerima path lokal, #anchor, http(s), mailto, dan tel.
func validateURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2000 || strings.ContainsAny(raw, " \t\r\n\x00\\") {
		return "", invalidf("URL kosong, terlalu panjang, atau mengandung karakter tidak valid")
	}
	if strings.HasPrefix(raw, "#") || (strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//")) {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", invalidf("URL tidak valid")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return "", invalidf("URL tidak valid")
		}
	case "mailto", "tel":
	default:
		return "", invalidf("skema URL tidak diizinkan")
	}
	return raw, nil
}

func validMediaID(id string) (string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if !uuidRe.MatchString(id) {
		return "", invalidf("media_id tidak valid")
	}
	return id, nil
}

// --- paragraph ---

type paragraphData struct {
	Text  string `json:"text"`
	Align string `json:"align,omitempty"`
}

func normParagraph(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d paragraphData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	var err error
	if d.Text, err = e.inline(d.Text, 20000); err != nil {
		return nil, err
	}
	if d.Align, err = enum(d.Align, "align", "", "left", "center", "right"); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderParagraph(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d paragraphData
	if err := decode(raw, &d); err != nil {
		return err
	}
	text := e.Reg.inline.Sanitize(d.Text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	fmt.Fprintf(w, "<p class=\"nusa-block nusa-paragraph%s\">%s</p>\n", alignClass(d.Align), text)
	return nil
}

func textParagraph(e *Env, raw json.RawMessage) string {
	var d paragraphData
	if decode(raw, &d) != nil {
		return ""
	}
	return e.stripHTML(d.Text)
}

// --- heading ---

type headingData struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Align string `json:"align,omitempty"`
}

func normHeading(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d headingData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	if d.Level == 0 {
		d.Level = 2
	}
	if d.Level < 2 || d.Level > 6 {
		return nil, invalidf("level judul harus 2-6")
	}
	var err error
	if d.Text, err = e.inline(d.Text, 500); err != nil {
		return nil, err
	}
	if d.Align, err = enum(d.Align, "align", "", "left", "center", "right"); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderHeading(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d headingData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if d.Level < 2 || d.Level > 6 {
		return invalidf("level judul tidak valid")
	}
	text := e.Reg.inline.Sanitize(d.Text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	fmt.Fprintf(w, "<h%d class=\"nusa-block nusa-heading%s\">%s</h%d>\n", d.Level, alignClass(d.Align), text, d.Level)
	return nil
}

func textHeading(e *Env, raw json.RawMessage) string {
	var d headingData
	if decode(raw, &d) != nil {
		return ""
	}
	return e.stripHTML(d.Text)
}

// --- image ---

type imageData struct {
	MediaID string `json:"media_id"`
	Alt     string `json:"alt,omitempty"`
	Caption string `json:"caption,omitempty"`
	Align   string `json:"align,omitempty"`
	Link    string `json:"link,omitempty"`
}

func normImage(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d imageData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	var err error
	if d.MediaID, err = validMediaID(d.MediaID); err != nil {
		return nil, err
	}
	if d.Alt, err = line(d.Alt, 300); err != nil {
		return nil, err
	}
	if d.Caption, err = e.inline(d.Caption, 500); err != nil {
		return nil, err
	}
	if d.Align, err = enum(d.Align, "align", "", "left", "center", "right", "wide", "full"); err != nil {
		return nil, err
	}
	if d.Link != "" {
		if d.Link, err = validateURL(d.Link); err != nil {
			return nil, err
		}
	}
	return marshal(d)
}

func renderImage(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d imageData
	if err := decode(raw, &d); err != nil {
		return err
	}
	info, ok := e.resolve(d.MediaID)
	if !ok {
		return nil // media sudah dihapus: blok dilewati
	}
	fmt.Fprintf(w, "<figure class=\"nusa-block nusa-image%s\">", alignClass(d.Align))
	if d.Link != "" {
		fmt.Fprintf(w, "<a href=\"%s\">", html.EscapeString(d.Link))
	}
	writeImg(w, info, d.Alt)
	if d.Link != "" {
		w.WriteString("</a>")
	}
	if c := e.Reg.inline.Sanitize(d.Caption); strings.TrimSpace(c) != "" {
		fmt.Fprintf(w, "<figcaption>%s</figcaption>", c)
	}
	w.WriteString("</figure>\n")
	return nil
}

func mediaImage(_ *Env, raw json.RawMessage) []string {
	var d imageData
	if decode(raw, &d) != nil || d.MediaID == "" {
		return nil
	}
	return []string{d.MediaID}
}

func (e *Env) resolve(id string) (MediaInfo, bool) {
	if e.Media == nil {
		return MediaInfo{}, false
	}
	return e.Media.ResolveMedia(id)
}

func writeImg(w *strings.Builder, m MediaInfo, alt string) {
	fmt.Fprintf(w, "<img src=\"%s\" alt=\"%s\"", html.EscapeString(m.URL), html.EscapeString(alt))
	if m.Width > 0 && m.Height > 0 {
		fmt.Fprintf(w, " width=\"%d\" height=\"%d\"", m.Width, m.Height)
	}
	w.WriteString(" loading=\"lazy\" decoding=\"async\">")
}

// --- gallery ---

type galleryImage struct {
	MediaID string `json:"media_id"`
	Alt     string `json:"alt,omitempty"`
	Caption string `json:"caption,omitempty"`
}

type galleryData struct {
	Columns int            `json:"columns"`
	Images  []galleryImage `json:"images"`
}

func normGallery(_ *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d galleryData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	if d.Columns == 0 {
		d.Columns = 3
	}
	if d.Columns < 1 || d.Columns > 6 {
		return nil, invalidf("jumlah kolom galeri harus 1-6")
	}
	if len(d.Images) > 50 {
		return nil, invalidf("galeri maksimal 50 gambar")
	}
	for i := range d.Images {
		var err error
		if d.Images[i].MediaID, err = validMediaID(d.Images[i].MediaID); err != nil {
			return nil, err
		}
		if d.Images[i].Alt, err = line(d.Images[i].Alt, 300); err != nil {
			return nil, err
		}
		if d.Images[i].Caption, err = line(d.Images[i].Caption, 300); err != nil {
			return nil, err
		}
	}
	return marshal(d)
}

func renderGallery(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d galleryData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if d.Columns < 1 || d.Columns > 6 {
		return invalidf("jumlah kolom galeri tidak valid")
	}
	var items strings.Builder
	for _, img := range d.Images {
		info, ok := e.resolve(img.MediaID)
		if !ok {
			continue
		}
		items.WriteString("<li>")
		writeImg(&items, info, img.Alt)
		if img.Caption != "" {
			fmt.Fprintf(&items, "<span class=\"nusa-gallery-caption\">%s</span>", html.EscapeString(img.Caption))
		}
		items.WriteString("</li>")
	}
	if items.Len() == 0 {
		return nil
	}
	fmt.Fprintf(w, "<figure class=\"nusa-block nusa-gallery nusa-gallery-cols-%d\"><ul>%s</ul></figure>\n", d.Columns, items.String())
	return nil
}

func mediaGallery(_ *Env, raw json.RawMessage) []string {
	var d galleryData
	if decode(raw, &d) != nil {
		return nil
	}
	ids := make([]string, 0, len(d.Images))
	for _, i := range d.Images {
		ids = append(ids, i.MediaID)
	}
	return ids
}

// --- quote ---

type quoteData struct {
	Text     string `json:"text"`
	Citation string `json:"citation,omitempty"`
}

func normQuote(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d quoteData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	var err error
	if d.Text, err = e.inline(d.Text, 5000); err != nil {
		return nil, err
	}
	if d.Citation, err = line(d.Citation, 200); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderQuote(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d quoteData
	if err := decode(raw, &d); err != nil {
		return err
	}
	text := e.Reg.inline.Sanitize(d.Text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	fmt.Fprintf(w, "<figure class=\"nusa-block nusa-quote\"><blockquote><p>%s</p></blockquote>", text)
	if d.Citation != "" {
		fmt.Fprintf(w, "<figcaption>%s</figcaption>", html.EscapeString(d.Citation))
	}
	w.WriteString("</figure>\n")
	return nil
}

func textQuote(e *Env, raw json.RawMessage) string {
	var d quoteData
	if decode(raw, &d) != nil {
		return ""
	}
	return e.stripHTML(d.Text)
}

// --- list ---

type listData struct {
	Ordered bool     `json:"ordered"`
	Items   []string `json:"items"`
}

func normList(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d listData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	if len(d.Items) > 200 {
		return nil, invalidf("daftar maksimal 200 butir")
	}
	items := make([]string, 0, len(d.Items))
	for _, it := range d.Items {
		s, err := e.inline(it, 1000)
		if err != nil {
			return nil, err
		}
		if s != "" {
			items = append(items, s)
		}
	}
	d.Items = items
	return marshal(d)
}

func renderList(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d listData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if len(d.Items) == 0 {
		return nil
	}
	tag := "ul"
	if d.Ordered {
		tag = "ol"
	}
	fmt.Fprintf(w, "<%s class=\"nusa-block nusa-list\">", tag)
	for _, it := range d.Items {
		fmt.Fprintf(w, "<li>%s</li>", e.Reg.inline.Sanitize(it))
	}
	fmt.Fprintf(w, "</%s>\n", tag)
	return nil
}

func textList(e *Env, raw json.RawMessage) string {
	var d listData
	if decode(raw, &d) != nil {
		return ""
	}
	parts := make([]string, 0, len(d.Items))
	for _, it := range d.Items {
		parts = append(parts, e.stripHTML(it))
	}
	return strings.Join(parts, "\n")
}

// --- code ---

type codeData struct {
	Language string `json:"language,omitempty"`
	Code     string `json:"code"`
}

func normCode(_ *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d codeData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	d.Language = strings.ToLower(strings.TrimSpace(d.Language))
	if !langRe.MatchString(d.Language) {
		return nil, invalidf("bahasa kode tidak valid")
	}
	var err error
	if d.Code, err = multiline(d.Code, 100000); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderCode(_ *Env, w *strings.Builder, raw json.RawMessage) error {
	var d codeData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if !langRe.MatchString(d.Language) {
		return invalidf("bahasa kode tidak valid")
	}
	cls := ""
	if d.Language != "" {
		cls = fmt.Sprintf(" class=\"language-%s\"", d.Language)
	}
	fmt.Fprintf(w, "<pre class=\"nusa-block nusa-code\"><code%s>%s</code></pre>\n", cls, html.EscapeString(d.Code))
	return nil
}

// --- separator ---

type separatorData struct {
	Style string `json:"style,omitempty"`
}

func normSeparator(_ *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d separatorData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	var err error
	if d.Style, err = enum(d.Style, "style", "line", "line", "dots"); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderSeparator(_ *Env, w *strings.Builder, raw json.RawMessage) error {
	var d separatorData
	if err := decode(raw, &d); err != nil {
		return err
	}
	style, err := enum(d.Style, "style", "line", "line", "dots")
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "<hr class=\"nusa-block nusa-separator nusa-separator-%s\">\n", style)
	return nil
}

// --- button ---

type buttonData struct {
	Text   string `json:"text"`
	URL    string `json:"url"`
	Style  string `json:"style,omitempty"`
	NewTab bool   `json:"new_tab,omitempty"`
}

func normButton(_ *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d buttonData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	var err error
	if d.Text, err = line(d.Text, 100); err != nil {
		return nil, err
	}
	if d.Text == "" {
		return nil, invalidf("teks tombol wajib diisi")
	}
	if d.URL, err = validateURL(d.URL); err != nil {
		return nil, err
	}
	if d.Style, err = enum(d.Style, "style", "primary", "primary", "secondary", "outline"); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderButton(_ *Env, w *strings.Builder, raw json.RawMessage) error {
	var d buttonData
	if err := decode(raw, &d); err != nil {
		return err
	}
	u, err := validateURL(d.URL)
	if err != nil {
		return err
	}
	style, err := enum(d.Style, "style", "primary", "primary", "secondary", "outline")
	if err != nil {
		return err
	}
	attrs := ""
	if d.NewTab {
		attrs = " target=\"_blank\" rel=\"noopener noreferrer\""
	}
	fmt.Fprintf(w, "<div class=\"nusa-block nusa-button-wrap\"><a class=\"nusa-button nusa-button-%s\" href=\"%s\"%s>%s</a></div>\n",
		style, html.EscapeString(u), attrs, html.EscapeString(d.Text))
	return nil
}

// --- video ---

type videoData struct {
	URL      string `json:"url,omitempty"` // input saja; tidak disimpan
	Provider string `json:"provider,omitempty"`
	VideoID  string `json:"video_id,omitempty"`
	Caption  string `json:"caption,omitempty"`
}

func parseVideoURL(raw string) (provider, id string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch host {
	case "youtube.com", "m.youtube.com", "youtube-nocookie.com":
		if v := u.Query().Get("v"); ytIDRe.MatchString(v) {
			return "youtube", v, true
		}
		if len(parts) == 2 && (parts[0] == "embed" || parts[0] == "shorts" || parts[0] == "live") && ytIDRe.MatchString(parts[1]) {
			return "youtube", parts[1], true
		}
	case "youtu.be":
		if len(parts) == 1 && ytIDRe.MatchString(parts[0]) {
			return "youtube", parts[0], true
		}
	case "vimeo.com", "player.vimeo.com":
		if last := parts[len(parts)-1]; vimeoIDRe.MatchString(last) {
			return "vimeo", last, true
		}
	}
	return "", "", false
}

func validVideo(provider, id string) bool {
	switch provider {
	case "youtube":
		return ytIDRe.MatchString(id)
	case "vimeo":
		return vimeoIDRe.MatchString(id)
	}
	return false
}

func normVideo(_ *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d videoData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	if d.URL != "" {
		p, id, ok := parseVideoURL(d.URL)
		if !ok {
			return nil, invalidf("URL video tidak didukung (hanya YouTube dan Vimeo)")
		}
		d.Provider, d.VideoID = p, id
	}
	if !validVideo(d.Provider, d.VideoID) {
		return nil, invalidf("video tidak valid")
	}
	d.URL = ""
	var err error
	if d.Caption, err = line(d.Caption, 300); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderVideo(_ *Env, w *strings.Builder, raw json.RawMessage) error {
	var d videoData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if !validVideo(d.Provider, d.VideoID) {
		return invalidf("video tidak valid")
	}
	src := "https://www.youtube-nocookie.com/embed/" + d.VideoID
	if d.Provider == "vimeo" {
		src = "https://player.vimeo.com/video/" + d.VideoID + "?dnt=1"
	}
	fmt.Fprintf(w, "<figure class=\"nusa-block nusa-video\"><div class=\"nusa-video-frame\"><iframe src=\"%s\" title=\"Video\" loading=\"lazy\" allowfullscreen referrerpolicy=\"strict-origin-when-cross-origin\"></iframe></div>", html.EscapeString(src))
	if d.Caption != "" {
		fmt.Fprintf(w, "<figcaption>%s</figcaption>", html.EscapeString(d.Caption))
	}
	w.WriteString("</figure>\n")
	return nil
}

// --- html bebas (disanitasi) ---

type htmlData struct {
	HTML string `json:"html"`
}

func normHTML(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d htmlData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	s, err := multiline(d.HTML, 100000)
	if err != nil {
		return nil, err
	}
	d.HTML = e.Reg.rich.Sanitize(s)
	return marshal(d)
}

func renderHTML(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d htmlData
	if err := decode(raw, &d); err != nil {
		return err
	}
	out := e.Reg.rich.Sanitize(d.HTML)
	if strings.TrimSpace(out) == "" {
		return nil
	}
	fmt.Fprintf(w, "<div class=\"nusa-block nusa-html\">%s</div>\n", out)
	return nil
}

func textHTML(e *Env, raw json.RawMessage) string {
	var d htmlData
	if decode(raw, &d) != nil {
		return ""
	}
	return e.stripHTML(d.HTML)
}

// --- columns ---

type columnData struct {
	Blocks []Block `json:"blocks"`
}

type columnsData struct {
	Columns []columnData `json:"columns"`
}

func normColumns(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	if e.Depth+1 >= MaxDepth {
		return nil, invalidf("kolom tidak boleh berada di dalam kolom")
	}
	var d columnsData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	if len(d.Columns) < 2 || len(d.Columns) > 4 {
		return nil, invalidf("jumlah kolom harus 2-4")
	}
	for i := range d.Columns {
		e.Depth++
		blocks, err := e.Reg.normalizeBlocks(e, d.Columns[i].Blocks, fmt.Sprintf("columns[%d].blocks", i))
		e.Depth--
		if err != nil {
			return nil, err
		}
		d.Columns[i].Blocks = blocks
	}
	return marshal(d)
}

func renderColumns(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d columnsData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if len(d.Columns) < 2 || len(d.Columns) > 4 {
		return invalidf("jumlah kolom tidak valid")
	}
	fmt.Fprintf(w, "<div class=\"nusa-block nusa-columns nusa-columns-%d\">", len(d.Columns))
	for _, c := range d.Columns {
		w.WriteString("<div class=\"nusa-column\">")
		e.Reg.renderBlocks(e, w, c.Blocks)
		w.WriteString("</div>")
	}
	w.WriteString("</div>\n")
	return nil
}

func textColumns(e *Env, raw json.RawMessage) string {
	var d columnsData
	if decode(raw, &d) != nil {
		return ""
	}
	var parts []string
	for _, c := range d.Columns {
		e.Reg.collectText(e, c.Blocks, &parts)
	}
	return strings.Join(parts, "\n")
}

func mediaColumns(e *Env, raw json.RawMessage) []string {
	var d columnsData
	if decode(raw, &d) != nil {
		return nil
	}
	var ids []string
	for _, c := range d.Columns {
		e.Reg.collectMedia(e, c.Blocks, &ids)
	}
	return ids
}

// --- spacer ---

type spacerData struct {
	Size string `json:"size,omitempty"`
}

func normSpacer(_ *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d spacerData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	var err error
	if d.Size, err = enum(d.Size, "size", "md", "sm", "md", "lg", "xl"); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderSpacer(_ *Env, w *strings.Builder, raw json.RawMessage) error {
	var d spacerData
	if err := decode(raw, &d); err != nil {
		return err
	}
	size, err := enum(d.Size, "size", "md", "sm", "md", "lg", "xl")
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "<div class=\"nusa-block nusa-spacer nusa-spacer-%s\" aria-hidden=\"true\"></div>\n", size)
	return nil
}

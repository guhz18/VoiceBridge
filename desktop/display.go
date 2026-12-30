package main

import (
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"runtime"
	"strconv"
	"time"

	qr "github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	width  = 676
	height = 438
	white  = 0xffffff
	paper  = 0xf3f6f6
	ink    = 0x142e35
	muted  = 0x526b73
	teal   = 0x007869
	mint   = 0xdef4ee
	line   = 0xdde6e6
	alert  = 0x9d5514
)

//go:embed regular.ttf
var regular []byte

//go:embed bold.ttf
var bold []byte

//go:embed NOTICE.txt
var notices string

type area struct {
	image.Rectangle
	id string
}
type display struct {
	*bridge
	networks      []network
	index         int
	err, hover    string
	buttons       []area
	current       state
	rendered      string
	scale         float64
	img           *image.RGBA
	fonts         [2]*opentype.Font
	faces         map[int]font.Face
	nextCheck     time.Time
	log           history
	historyFailed bool
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--licenses" {
		fmt.Print(notices)
		return
	}
	runtime.LockOSThread()
	d := &display{bridge: &bridge{}, faces: map[int]font.Face{}}
	d.fonts[0], _ = opentype.Parse(regular)
	d.fonts[1], _ = opentype.Parse(bold)
	d.archive = d.log.save
	d.connect(0)
	defer d.reset(true)
	runWindow(d)
}

func (d *display) connect(index int) {
	d.reset(true)
	d.networks = addresses()
	d.err = ""
	ip := ""
	if len(d.networks) > 0 {
		d.index = index % len(d.networks)
		ip = d.networks[d.index].ip
	}
	if err := d.start(ip); err != nil {
		d.err = err.Error()
	}
	d.nextCheck = time.Now().Add(4 * time.Second)
	d.img = nil
}
func (d *display) tick() bool {
	if time.Now().After(d.nextCheck) {
		d.nextCheck = time.Now().Add(4 * time.Second)
		nets := addresses()
		if len(nets) != len(d.networks) || (len(nets) > 0 && nets[d.index].ip != d.networks[d.index].ip) {
			if d.snapshot().peer == "" {
				d.connect(0)
			}
		}
	}
	s := d.snapshot()
	if s == d.current && d.img != nil && d.rendered == d.hover {
		return false
	}
	d.current = s
	d.img = nil
	return true
}
func (d *display) hit(x, y int) string {
	for _, a := range d.buttons {
		if image.Pt(x, y).In(a.Rectangle) {
			return a.id
		}
	}
	return ""
}
func (d *display) click(x, y int) {
	switch d.hit(x, y) {
	case "refresh", "disconnect":
		d.reset(false)
	case "pause":
		d.toggle()
	case "switch":
		d.connect(d.index + 1)
	case "reload":
		d.connect(0)
	case "history":
		d.historyFailed = !d.log.show()
	}
	d.hover = ""
	d.img = nil
}

func clr(v int) color.RGBA     { return color.RGBA{byte(v >> 16), byte(v >> 8), byte(v), 255} }
func (d *display) p(n int) int { return int(math.Round(float64(n) * d.scale)) }
func (d *display) box(x, y, w, h, r, c int) {
	x1, y1 := d.p(x), d.p(y)
	x2, y2 := d.p(x+w), d.p(y+h)
	rad := d.p(r)
	src := image.NewUniform(clr(c))
	draw.Draw(d.img, image.Rect(x1, y1+rad, x2, y2-rad), src, image.Point{}, draw.Src)
	for i := 0; i < rad; i++ {
		rr := float64(rad)
		v := rr - float64(i) - 0.5
		left := rr - math.Sqrt(rr*rr-v*v)
		l := int(math.Ceil(left))
		for _, py := range []int{y1 + i, y2 - 1 - i} {
			draw.Draw(d.img, image.Rect(x1+l, py, x2-l, py+1), src, image.Point{}, draw.Src)
			if l > 0 {
				alpha := image.NewUniform(color.Alpha{A: uint8((float64(l) - left) * 255)})
				for _, px := range []int{x1 + l - 1, x2 - l} {
					draw.DrawMask(d.img, image.Rect(px, py, px+1, py+1), src, image.Point{}, alpha, image.Point{}, draw.Over)
				}
			}
		}
	}
}
func (d *display) text(s string, x, cy, size, c int, strong, center bool) {
	pixels := d.p(size)
	variant := 0
	if strong {
		variant = 1
	}
	key := pixels*2 + variant
	f, ok := d.faces[key]
	if !ok {
		f, _ = opentype.NewFace(d.fonts[variant], &opentype.FaceOptions{Size: float64(pixels), DPI: 72, Hinting: font.HintingNone})
		d.faces[key] = f
	}
	drawer := font.Drawer{Dst: d.img, Src: image.NewUniform(clr(c)), Face: f}
	xx := d.p(x)
	if center {
		xx -= drawer.MeasureString(s).Round() / 2
	}
	drawer.Dot = fixed.P(xx, d.p(cy)+int(math.Round(.365*float64(pixels))))
	drawer.DrawString(s)
}
func (d *display) btn(id, s string, x, y, w int, primary bool) {
	d.buttons = append(d.buttons, area{image.Rect(x, y, x+w, y+38), id})
	bg, fg := 0xe6eeed, ink
	if primary {
		bg, fg = teal, white
	}
	if d.hover == id {
		if primary {
			bg = 0x005d54
		} else {
			bg = 0xd6e5e3
		}
	}
	d.box(x, y, w, 38, 10, bg)
	d.text(s, x+w/2, y+19, 14, fg, true, true)
}
func (d *display) wave(cx, cy, unit, col int) {
	for i, h := range []int{3, 6, 10, 5, 3} {
		d.box(cx+(i-2)*unit*2-unit/2, cy-h*unit/2, unit, h*unit, unit/2, col)
	}
}
func (d *display) qrCode(value string) {
	code, err := qr.New(value, qr.Medium)
	if err != nil {
		return
	}
	matrix := code.Bitmap()
	step := d.p(256) / len(matrix)
	originX := d.p(175) - step*len(matrix)/2
	originY := d.p(224) - step*len(matrix)/2
	dark := image.NewUniform(clr(0x0b2329))
	for j, row := range matrix {
		for i, on := range row {
			if on {
				x, y := originX+i*step, originY+j*step
				draw.Draw(d.img, image.Rect(x, y, x+step, y+step), dark, image.Point{}, draw.Src)
			}
		}
	}
}
func (d *display) render(scale float64) *image.RGBA {
	if d.img != nil && d.scale == scale && d.current == d.snapshot() && d.rendered == d.hover {
		return d.img
	}
	d.scale = scale
	d.current = d.snapshot()
	s := d.current
	d.rendered = d.hover
	d.img = image.NewRGBA(image.Rect(0, 0, d.p(width), d.p(height)))
	d.buttons = nil
	d.box(0, 0, width, height, 0, paper)
	d.box(28, 22, 42, 42, 13, teal)
	d.wave(49, 43, 3, white)
	d.text("声桥", 82, 42, 22, ink, true, false)
	d.box(148, 34, 1, 19, 0, 0xc9d6d6)
	d.text("手机输入助手", 164, 43, 15, muted, false, false)
	bg, fg, status := mint, teal, "等待扫码"
	if s.peer != "" {
		status = "已连接"
	}
	if s.paused {
		status = "暂停同步"
		bg, fg = 0xffecd5, alert
	}
	if d.err != "" {
		status = "未就绪"
		bg, fg = 0xffecd5, alert
	}
	d.box(542, 26, 106, 34, 17, bg)
	d.box(557, 39, 8, 8, 4, fg)
	d.text(status, 602, 43, 14, fg, true, true)
	d.box(26, 85, 624, 278, 20, line)
	d.box(27, 86, 622, 276, 19, white)
	hist := "历史记录"
	if d.historyFailed {
		hist = "打开失败，重试"
	}
	d.btn("history", hist, 276, 381, 132, false)
	if d.err != "" {
		d.text("请检查网络连接", 338, 178, 25, ink, true, true)
		d.text(d.err, 338, 220, 16, muted, false, true)
		d.btn("reload", "重新检测", 274, 261, 128, true)
		if len(d.networks) > 1 {
			d.btn("switch", "切换网卡", 540, 380, 108, false)
		}
		return d.img
	}
	d.box(322, 121, 1, 206, 0, line)
	if s.peer == "" {
		d.qrCode(s.qr)
		d.text("扫码连接电脑", 355, 132, 24, ink, true, false)
		for i, txt := range []string{"手机和电脑连接同一 Wi-Fi", "打开手机端「声桥」扫码", "在电脑上点选要输入的位置"} {
			y := 188 + i*45
			d.box(355, y-13, 26, 26, 13, mint)
			d.text(strconv.Itoa(i+1), 368, y, 14, teal, true, true)
			d.text(txt, 394, y, 15, ink, false, false)
		}
		d.text("二维码每 5 分钟更新，仅限一部手机", 355, 328, 13, muted, false, false)
		if len(d.networks) > 1 {
			d.btn("switch", "切换网卡", 423, 381, 104, false)
		}
		d.btn("refresh", "刷新二维码", 537, 381, 112, true)
	} else {
		d.box(68, 124, 213, 200, 20, 0xeaf7f4)
		d.wave(174, 172, 6, teal)
		d.text(fmt.Sprintf("%d", s.count), 174, 242, 38, ink, true, true)
		d.text("最近同步字数", 174, 294, 14, muted, false, true)
		title, btn := "可以开始输入了", "暂停同步"
		a, b := "请把光标放在目标输入框中。", "换位置前，先在手机上点「新片段」。"
		if s.message != "" && s.message != "OK" {
			title = "等待输入光标"
			a = "点选电脑上的文本输入框。"
			b = "手机点「发送」可改存电脑剪贴板。"
			if s.message == "CLIP" {
				title = "已复制到剪贴板"
				a = "在需要的位置粘贴即可。"
				b = "已保存到本机历史记录。"
			}
			if s.message == "HISTORY" {
				title = "历史记录写入失败"
				a = "请检查本机目录的写入权限。"
				b = "手机上的文字仍然保留。"
			}
			if s.message == "RESET" || s.message == "MOVED" {
				title = "输入位置已改变"
				a = "请先检查已输入的内容。"
				b = "点「新片段」开始下一段输入。"
			}
			if s.message == "COPY_FAILED" {
				title = "剪贴板不可用"
				a = "请稍后再试。"
				b = "手机上的文字仍然保留。"
			}
		}
		if s.paused {
			title, btn = "已暂停同步", "继续同步"
			a, b = "暂停期间电脑不会接收文字。", "恢复前请确认电脑光标的位置。"
		}
		d.text(title, 351, 137, 23, ink, true, false)
		d.text("手机  "+s.peer, 353, 179, 14, teal, true, false)
		d.text(a, 353, 227, 14, muted, false, false)
		d.text(b, 353, 255, 14, muted, false, false)
		d.btn("pause", btn, 352, 293, 136, true)
		d.btn("disconnect", "断开连接", 498, 293, 115, false)
		d.text("仅在局域网内传输", 563, 400, 13, muted, false, true)
	}
	d.box(33, 396, 8, 8, 4, teal)
	d.text("本机  "+s.addr, 52, 400, 14, muted, false, false)
	return d.img
}

package service

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"slices"
)

// sharedAvatarUsers is how many accounts may already hold a picture before it
// is taken for a provider's default. Measured on 2026-12-29 over the 10,324
// pictures adopted so far: nobody's own picture was held by more than 4
// accounts, and every provider default by 17 to 132.
const sharedAvatarUsers = 5

// providerDefaultHashes are the default pictures of Hikarinagi (12) and Google
// (the 2 grey silhouettes), by the hash the image service stores them under.
// The other defaults differ per account and are recognised by isNameTile and
// isIdenticon.
var providerDefaultHashes = []string{
	"eb5e8d074e0f877c1dcb49995d06fdaefc61399d362127e4347edea7a568d1ee",
	"4f3454ec080b58e306e4fddbd1f818efbc2616c84fd68a49f3c2ed6066df0455",
	"8c99553cfa121ffc0262d770c9bd1a51d615587625533e2e61032402af6db018",
	"eb402b901ea4d12f83442c49c49f20b6ff33e04bc33931a1b5028d8d5870deba",
	"97e46c4df6a5deaaa320fa72626df5ae3c454e51cb8c3fb4a1544c40b2df626b",
	"bf288e74852e3cd23c9d683dd974cc663590b6fcd228e9984ff063c2e736da44",
	"a90e039b62132b060334f2cad55bb023c91ed7d488a93e691b21d195a90c57a4",
	"2ea076a1fc88323637f9e4d6fa0cedce2e3e62cb1908fb64138b7de527405c86",
	"db97e932ea732f0effa93fc70e85ed3cfca2e16845f990ff44c8eaebcba06eea",
	"bd2c04d573fc699552cda4e2540ee6231646d7de91fe8a217c06a3975073a868",
	"43a0776dc2862a288a6a11107426f843bc0d38ec24a68145f357851a26b4a460",
	"f404d4f74814b6ccbbb1a0d448c87f711392213db149e62ec3bd2a495ae018f2",
	"653f73dde99fede7a5ebaed7a14dad72c299935d3b9a0bad7420769cc8186a32",
	"3687f17eac8d7aa5434e108257aa75fbeb4cbde8e067f2152935e626bb3362ec",
}

func isProviderDefaultHash(hash string) bool {
	return slices.Contains(providerDefaultHashes, hash)
}

const (
	avatarGrid      = 100
	avatarMaxPixels = 4096 * 4096
)

type rgb [3]float64

func (a rgb) dist(b rgb) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// isGeneratedAvatar reports whether the picture is one a provider draws for an
// account that never set its own: Google's name tile or GitHub's identicon. A
// format that cannot be decoded here is not one of them.
func isGeneratedAvatar(body []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || cfg.Width*cfg.Height > avatarMaxPixels || cfg.Width != cfg.Height {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return false
	}
	grid := sampleAvatar(img)
	return isNameTile(grid) || isIdenticon(grid)
}

type avatarPixels [avatarGrid][avatarGrid]rgb

func sampleAvatar(img image.Image) *avatarPixels {
	b := img.Bounds()
	var out avatarPixels
	for y := range avatarGrid {
		for x := range avatarGrid {
			r, g, bl, _ := img.At(b.Min.X+(2*x+1)*b.Dx()/(2*avatarGrid), b.Min.Y+(2*y+1)*b.Dy()/(2*avatarGrid)).RGBA()
			out[y][x] = rgb{float64(r >> 8), float64(g >> 8), float64(bl >> 8)}
		}
	}
	return &out
}

// nameTileColours are the backgrounds Google draws name tiles on, as measured
// from 3,605 of them.
var nameTileColours = []rgb{
	{119, 145, 157}, {125, 87, 193}, {69, 90, 99}, {142, 109, 99}, {123, 31, 162}, {93, 106, 192}, {172, 71, 187},
	{81, 45, 169}, {93, 65, 56}, {236, 65, 122}, {52, 105, 30}, {103, 159, 56}, {194, 24, 91}, {0, 77, 64},
	{0, 87, 155}, {190, 54, 11}, {0, 152, 167}, {3, 136, 210}, {243, 81, 29}, {0, 137, 123}, {239, 108, 0},
}

// isNameTile: white text on one flat colour of Google's palette.
func isNameTile(px *avatarPixels) bool {
	var edge []rgb
	for y := range avatarGrid {
		if y < 6 || y >= avatarGrid-6 {
			edge = append(edge, px[y][:]...)
		}
	}
	bg := medianColour(edge)
	if !slices.ContainsFunc(nameTileColours, func(c rgb) bool {
		return math.Abs(c[0]-bg[0]) <= 7 && math.Abs(c[1]-bg[1]) <= 7 && math.Abs(c[2]-bg[2]) <= 7
	}) {
		return false
	}

	axis := rgb{255 - bg[0], 255 - bg[1], 255 - bg[2]}
	length := axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2]
	var border, flat, onAxis, ink int
	for y := range avatarGrid {
		for x := range avatarGrid {
			p := px[y][x]
			if y < 14 || y >= avatarGrid-14 || x < 5 || x >= avatarGrid-5 {
				border++
				if p.dist(bg) < 22 {
					flat++
				}
			}
			t := ((p[0]-bg[0])*axis[0] + (p[1]-bg[1])*axis[1] + (p[2]-bg[2])*axis[2]) / length
			t = min(max(t, 0), 1)
			if p.dist(rgb{bg[0] + t*axis[0], bg[1] + t*axis[1], bg[2] + t*axis[2]}) < 45 {
				onAxis++
			}
			if t > .5 {
				ink++
			}
		}
	}
	const total = avatarGrid * avatarGrid
	return float64(flat) >= .985*float64(border) && onAxis > total*97/100 && ink > total*4/1000 && ink < total*40/100
}

// isIdenticon: GitHub's 5x5 mirrored blocks of one colour on #f0f0f0, drawn on
// a 12x12 lattice whose outer cell is margin.
func isIdenticon(px *avatarPixels) bool {
	paper := rgb{240, 240, 240}
	margin := append(px[0][:], px[avatarGrid-1][:]...)
	if medianColour(margin).dist(paper) > 8 {
		return false
	}
	var filled [5][5]bool
	var inks []rgb
	for row := range 5 {
		for col := range 5 {
			c := px[avatarGrid*(2+2*row)/12][avatarGrid*(2+2*col)/12]
			if c.dist(paper) > 40 {
				filled[row][col] = true
				inks = append(inks, c)
			}
		}
	}
	if len(inks) == 0 {
		return false
	}
	ink := medianColour(inks)
	for row := range 5 {
		for col := range 2 {
			if filled[row][col] != filled[row][4-col] {
				return false
			}
		}
	}

	var match int
	for y := range avatarGrid {
		for x := range avatarGrid {
			want := paper
			row, col := latticeCell(y), latticeCell(x)
			if row >= 0 && col >= 0 && filled[row][col] {
				want = ink
			}
			if px[y][x].dist(want) < 30 {
				match++
			}
		}
	}
	return match > avatarGrid*avatarGrid*93/100
}

func latticeCell(v int) int {
	n := (2*v + 1) * 12 / (2 * avatarGrid)
	if n < 1 || n > 10 {
		return -1
	}
	return (n - 1) / 2
}

func medianColour(px []rgb) rgb {
	var out rgb
	channel := make([]float64, len(px))
	for i := range 3 {
		for j, p := range px {
			channel[j] = p[i]
		}
		slices.Sort(channel)
		out[i] = channel[len(channel)/2]
	}
	return out
}

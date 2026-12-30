package main

import "math"

// A onda grande: o docs/marca/onda/mark.svg (viewBox 64) desenhado em Go, em
// qualquer tamanho, sem imagem de origem, com o mesmo supersampling do resto.
// Cada forma é um traço do SVG: o ladrilho (rect rx=14, #070A09), os quatro
// colchetes de canto (traço 4, pontas redondas, #00E676) e as quatro barras
// (traço 5,6, pontas redondas, #F5F7F5). Quem mudar o arquivo muda estas
// constantes junto: ondagrande_test.go confere as medidas contra o arquivo.

const (
	gradeDaOnda          = 64.0
	raioDoLadrilhoGrande = 14.0
	tracoDosColchetes    = 4.0
	tracoDasBarras       = 5.6
)

// O colchete de cima à esquerda, em unidades da grade: o braço vertical de
// (10, 19) a (10, 15), o arco de raio 5 até (15, 10) e o braço horizontal até
// (19, 10). Os outros três são o espelho dele.
const (
	colcheteX, colcheteY = 10.0, 10.0 // o canto de fora da linha central
	colcheteRaio         = 5.0
	colcheteBraco        = 19.0 // até onde o braço vai, na mesma coordenada
)

// barrasDaOnda são as quatro barras: x do centro, y de cima e y de baixo da
// linha central (a ponta redonda passa disso em meio traço).
var barrasDaOnda = [4][3]float64{
	{19.5, 27, 37},
	{28, 18, 46},
	{36.5, 22, 42},
	{45, 28.5, 35.5},
}

// distanciaAoSegmentoVertical é a distância do ponto (x, y) ao segmento
// vertical em x = sx, de y0 a y1: o traço de ponta redonda é "a distância ao
// segmento até meia espessura".
func distanciaAoSegmentoVertical(x, y, sx, y0, y1 float64) float64 {
	return math.Hypot(x-sx, y-math.Max(y0, math.Min(y1, y)))
}

func distanciaAoSegmentoHorizontal(x, y, sy, x0, x1 float64) float64 {
	return math.Hypot(x-math.Max(x0, math.Min(x1, x)), y-sy)
}

// noColcheteGrande reporta se o ponto (em unidades da grade) está num dos
// quatro colchetes. Dobra os quatro cantos no de cima à esquerda.
func noColcheteGrande(x, y float64) bool {
	if x > gradeDaOnda/2 {
		x = gradeDaOnda - x
	}
	if y > gradeDaOnda/2 {
		y = gradeDaOnda - y
	}
	meio := tracoDosColchetes / 2
	cx, cy := colcheteX+colcheteRaio, colcheteY+colcheteRaio
	// O braço vertical (em x = 10, de y = 15 a 19) e o horizontal (em y = 10,
	// de x = 15 a 19).
	if distanciaAoSegmentoVertical(x, y, colcheteX, cy, colcheteBraco) <= meio {
		return true
	}
	if distanciaAoSegmentoHorizontal(x, y, colcheteY, cx, colcheteBraco) <= meio {
		return true
	}
	// O arco: o quarto de círculo de raio 5 centrado em (15, 15), do lado de
	// cima à esquerda; fora dele, as pontas já são os braços.
	if x <= cx && y <= cy {
		return math.Abs(math.Hypot(x-cx, y-cy)-colcheteRaio) <= meio
	}
	return false
}

// naBarraGrande reporta se o ponto está numa das quatro barras.
func naBarraGrande(x, y float64) bool {
	for _, b := range barrasDaOnda {
		if distanciaAoSegmentoVertical(x, y, b[0], b[1], b[2]) <= tracoDasBarras/2 {
			return true
		}
	}
	return false
}

// pixelsDaOndaGrande devolve o mark.svg em tam x tam, BGRA com alfa direto. Com
// ladrilho, é o arquivo inteiro; sem ele, só os colchetes e as barras sobre o
// transparente (o maskable põe o próprio fundo por baixo).
func pixelsDaOndaGrande(tam int, ladrilho bool) []byte {
	k := gradeDaOnda / float64(tam) // unidades da grade por pixel
	pix := make([]byte, tam*tam*4)
	for y := 0; y < tam; y++ {
		for x := 0; x < tam; x++ {
			var nLadrilho, nColchete, nBarra int
			for sy := 0; sy < subamostras; sy++ {
				py := (float64(y) + (float64(sy)+0.5)/subamostras) * k
				for sx := 0; sx < subamostras; sx++ {
					px := (float64(x) + (float64(sx)+0.5)/subamostras) * k
					switch {
					case naBarraGrande(px, py):
						nBarra++
					case noColcheteGrande(px, py):
						nColchete++
					case ladrilho && noLadrilho(px, py, gradeDaOnda, raioDoLadrilhoGrande):
						nLadrilho++
					}
				}
			}
			n := nBarra + nColchete + nLadrilho
			if n == 0 {
				continue
			}
			mistura := func(barra, colchete, fundo uint8) byte {
				return byte((nBarra*int(barra) + nColchete*int(colchete) + nLadrilho*int(fundo) + n/2) / n)
			}
			i := (y*tam + x) * 4
			pix[i] = mistura(0xF5, 0x76, byte(corDoLadrilho[2]))
			pix[i+1] = mistura(0xF7, 0xE6, byte(corDoLadrilho[1]))
			pix[i+2] = mistura(0xF5, 0x00, byte(corDoLadrilho[0]))
			pix[i+3] = byte((n*255 + subamostras*subamostras/2) / (subamostras * subamostras))
		}
	}
	return pix
}

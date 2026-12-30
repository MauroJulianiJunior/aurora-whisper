package tray

import "math"

// PixelsDoIcone desenha o ícone da bandeja em tam x tam pixels, BGRA com
// alfa direto (não pré-multiplicado) — o formato do bitmap de cor de 32
// bits que CreateIconIndirect espera, o mesmo dos arquivos .ico.
//
// # O desenho: a onda
//
// É o símbolo do sistema que o Mauro escolheu em 21-dez-2026 e que entrou em
// 30-dez-2026 (docs/marca/onda/mark-small.svg, a versão para 16–32 px): os
// colchetes de canto do design system do projeto emolduram a voz, e quatro
// barras de alturas diferentes, a segunda a mais alta e a quarta a mais
// baixa, formam a onda dentro da moldura, sem encostar nela.
//
// Substituiu o Pico estourado (29-set-2026, docs/marca/pico-estourado/, uma
// barra só que furava a moldura por cima e por baixo). O ícone de antes
// desse — um quadrado escuro com cinco barras cinza — era parecido demais com
// o do Wispr Flow, e o Mauro não o achou na bandeja por causa disso.
//
// # Cores
//
// Do design system (ver paleta): colchetes verdes, porque verde ali é
// "sistema ativo"; as barras em off-white na barra de tarefas escura e em
// preto na clara. Fundo transparente — o ícone não traz quadrado próprio,
// e por isso precisa de duas variantes (Tema).
//
// # Pausado
//
// Colchetes em cinza e, no lugar das quatro barras, o sinal de pausa: duas
// barras curtas DENTRO da moldura. Muda a forma, e não só a cor — quem não
// distingue verde de cinza vê a pausa do mesmo jeito.
//
// # Tamanho e nitidez
//
// tam vem de GetSystemMetrics(SM_CXSMICON): 16 px a 100% de escala, 20 a
// 125%, 24 a 150%, 32 a 200%. O desenho é feito no tamanho exato, e toda
// borda reta cai em coordenada inteira de pixel: ela sai com o pixel
// inteiro aceso ou inteiro apagado, nunca meio aceso. Só a curva do canto
// do colchete ganha meia-intensidade, que é o que a deixa redonda em vez de
// em escada. As barras têm ponta reta: a 16 px, uma ponta redonda de 2 px
// seriam dois pixels a 79%, e a onda sairia com as pontas cinza.
func PixelsDoIcone(tam int, tema Tema, pausado bool) []byte {
	if tam <= 0 {
		return nil
	}
	g := geometriaPara(tam)
	colchete, barra := paleta(tema, pausado)
	temBarra := g.naOnda
	if pausado {
		temBarra = g.naPausa
	}

	// Supersampling: sub x sub amostras por pixel. As amostras caem no
	// meio de cada subdivisão, nunca numa coordenada inteira, e por isso
	// uma borda alinhada ao pixel dá cobertura exata de 0 ou 1.
	const sub = 8
	pix := make([]byte, tam*tam*4)
	for y := 0; y < tam; y++ {
		for x := 0; x < tam; x++ {
			nColchete, nBarra := 0, 0
			for sy := 0; sy < sub; sy++ {
				py := float64(y) + (float64(sy)+0.5)/sub
				for sx := 0; sx < sub; sx++ {
					px := float64(x) + (float64(sx)+0.5)/sub
					switch {
					case g.noColchete(px, py):
						nColchete++
					case temBarra(px, py):
						nBarra++
					}
				}
			}
			n := nColchete + nBarra
			if n == 0 {
				continue
			}
			// As formas não se tocam, então um pixel de borda mistura uma
			// forma com o transparente, e quase nunca duas formas. Quando
			// mistura, a cor é a média pesada pela cobertura de cada uma.
			mistura := func(c1, c2 uint8) byte {
				return byte((nColchete*int(c1) + nBarra*int(c2) + n/2) / n)
			}
			i := (y*tam + x) * 4
			pix[i] = mistura(colchete.b, barra.b)
			pix[i+1] = mistura(colchete.g, barra.g)
			pix[i+2] = mistura(colchete.r, barra.r)
			pix[i+3] = byte((n*255 + sub*sub/2) / (sub * sub))
		}
	}
	return pix
}

// TamanhoDoIcone normaliza o que GetSystemMetrics(SM_CXSMICON) devolveu.
// Zero é o valor de falha da chamada, e desenhar em zero pixels não
// daria ícone nenhum; 16 é o tamanho a 100% de escala, o menor que o
// Windows usa.
func TamanhoDoIcone(metrica int) int {
	if metrica < 16 {
		return 16
	}
	return metrica
}

// cor é uma cor RGB de 8 bits por canal.
type cor struct{ r, g, b uint8 }

// Cores da paleta do projeto que o ícone usa. Os nomes à direita são os
// dos tokens de cor.
var (
	corVerde    = cor{0x00, 0xE6, 0x76} // systemGreen: ação, sistema ativo
	corOffWhite = cor{0xF5, 0xF7, 0xF5} // interfaceWhite: no lugar do branco puro
	corPreto    = cor{0x07, 0x0A, 0x09} // voidBlack
	corCinza    = cor{0x9A, 0xA4, 0xA0} // steelGray: processo, repouso
)

// paleta decide a cor dos colchetes e a das barras.
//
// Os colchetes são verdes nas duas barras de tarefas: no design system,
// verde "sinaliza capacidade, progresso, ação ou estado válido", e aqui é
// exatamente isso — o ditado está pronto. Pausado, eles vão para o cinza
// de processo, e o verde some junto com o estado que ele afirmava.
//
// As barras levam o contraste: off-white na barra de tarefas escura,
// preto na clara. Trocadas, sumiriam — off-white sobre a barra clara do
// Windows 11 fica perto de 1:1 (ver icone_test.go).
func paleta(tema Tema, pausado bool) (colchete, barra cor) {
	colchete, barra = corVerde, corOffWhite
	if pausado {
		colchete = corCinza
	}
	if tema == TemaClaro {
		barra = corPreto
	}
	return colchete, barra
}

// geometria é a onda em tam x tam, em coordenadas contínuas de pixel: o
// pixel (x, y) cobre [x, x+1) × [y, y+1).
//
// As proporções vêm do onda/mark-small.svg (viewBox 32), arredondadas para
// pixel inteiro em cada tamanho: a 16 e a 32 px o SVG e este desenho são o
// mesmo, ponto a ponto (um teste confere). Tudo o que é borda reta — os lados
// dos braços dos colchetes, os lados das barras — cai em coordenada inteira.
type geometria struct {
	tam float64

	// s é a espessura do traço dos colchetes.
	s float64
	// borda e topo são a borda EXTERNA da moldura, à esquerda e em cima;
	// à direita e embaixo, por simetria, tam-borda e tam-topo. A moldura é
	// quadrada: topo == borda.
	borda, topo float64
	// braco é o alcance de cada braço do colchete, da borda externa até a
	// ponta.
	braco float64
	// raioFora é o raio da curva do canto, no lado de fora do traço; o de
	// dentro é raioFora-s.
	raioFora float64

	// As quatro barras da onda, da esquerda para a direita, todas centradas
	// na altura do ícone: x0 é a borda esquerda, larg a largura e alt a altura.
	barras [4]barraDaOnda

	// O sinal de pausa: duas barras de larguraPausa separadas por vaoPausa,
	// centradas, com altPausa de altura.
	larguraPausa, vaoPausa, altPausa float64
}

// barraDaOnda é uma barra reta da onda, em pixels inteiros.
type barraDaOnda struct{ x0, larg, alt float64 }

// medidasDaOnda são as medidas das barras, em pixels, nos tamanhos que o
// Windows usa: largura, vãos (esquerdo, do meio e direito) e alturas, na ordem
// em que as barras aparecem (a do onda/mark.svg: média, a mais alta, alta, a
// mais baixa). Escolhidas olhando cada tamanho: a barra tem 2 px ou mais, entre
// duas barras sobra 1 px ou mais, as alturas seguem a ordem e a proporção da
// origem, e nenhuma barra encosta num colchete (nem na diagonal). 16 e 32 px
// são o onda/mark-small.svg, a 32 o dobro de 16.
var medidasDaOnda = map[int]struct {
	larg int
	vaos [3]int
	alts [4]int
}{
	16: {2, [3]int{1, 2, 1}, [4]int{6, 10, 8, 4}},
	20: {3, [3]int{1, 2, 1}, [4]int{6, 12, 10, 4}},
	24: {3, [3]int{1, 2, 1}, [4]int{6, 14, 10, 4}},
	32: {4, [3]int{2, 4, 2}, [4]int{12, 20, 16, 8}},
	40: {5, [3]int{2, 2, 2}, [4]int{10, 24, 18, 8}},
	48: {6, [3]int{3, 4, 3}, [4]int{14, 30, 22, 10}},
}

// medidasPara devolve as medidas da tabela e, para um tamanho fora dela
// (outras escalas, 28 ou 36 px), as calcula pela mesma regra: barra de tam/8,
// vão de metade dela, o do meio com 1 px a mais se a paridade pedir, e alturas
// pares (a paridade de tam, para ficarem centradas) na proporção da tabela.
func medidasPara(tam int) (larg int, vaos [3]int, alts [4]int) {
	if m, ok := medidasDaOnda[tam]; ok {
		return m.larg, m.vaos, m.alts
	}
	larg = max(2, (tam+4)/8)
	v := max(1, larg/2)
	vaos = [3]int{v, v, v}
	if (tam-(4*larg+3*v))%2 != 0 {
		vaos[1]++
	}
	// Alturas: fração de tam, levada à paridade de tam, em ordem estrita.
	par := func(f float64) int {
		h := int(math.Round(f*float64(tam)/2))*2 + tam%2
		return max(h, 2+tam%2)
	}
	alts = [4]int{par(0.34), par(0.62), par(0.5), par(0.25)}
	return larg, vaos, alts
}

func geometriaPara(tam int) geometria {
	// As divisões inteiras arredondam as proporções do mark-small.svg para
	// o pixel mais próximo: traço 2/32, borda 2/32, braço 6/32 além da borda.
	s := max(1, (tam+8)/16)   // 16→1, 20→1, 24→2, 32→2, 40→3, 48→3
	borda := s                // a moldura é quadrada e encosta no traço
	braco := (3*tam + 8) / 16 // 16→3, 20→4, 24→5, 32→6, 40→8, 48→9

	larg, vaos, alts := medidasPara(tam)
	total := 4*larg + vaos[0] + vaos[1] + vaos[2]
	// (tam-total) é par nas tabelas e no cálculo: a onda fica centrada com a
	// borda em pixel inteiro.
	x := float64((tam - total) / 2)
	var barras [4]barraDaOnda
	for i := range barras {
		barras[i] = barraDaOnda{x0: x, larg: float64(larg), alt: float64(alts[i])}
		x += float64(larg)
		if i < 3 {
			x += float64(vaos[i])
		}
	}

	// O sinal de pausa cabe no vão entre as pontas dos braços, com 1 px
	// de folga de cada lado, e tem a altura da 3ª barra da onda. Encostadas nos
	// braços, as duas barras viravam, com os colchetes, um "Ↄ C" no PNG.
	// Um terço do vão para cada barra e o resto no meio; o vão tem a
	// paridade de tam, então o sinal sai centrado.
	livre := tam - 2*(borda+braco+1) // 16→6, 20→8, 24→8, 32→14
	larguraPausa := max(1, livre/3)

	return geometria{
		tam:          float64(tam),
		s:            float64(s),
		borda:        float64(borda),
		topo:         float64(borda),
		braco:        float64(braco),
		raioFora:     math.Min(float64(braco-1), float64(s+max(1, tam/16))),
		barras:       barras,
		larguraPausa: float64(larguraPausa),
		vaoPausa:     float64(livre - 2*larguraPausa),
		altPausa:     float64(alts[2]),
	}
}

// dobra leva (x, y) para o quadrante de cima à esquerda. Os quatro
// colchetes são o mesmo, espelhado; testar só um basta.
func (g geometria) dobra(x, y float64) (float64, float64) {
	if x > g.tam/2 {
		x = g.tam - x
	}
	if y > g.tam/2 {
		y = g.tam - y
	}
	return x, y
}

// noColchete reporta se o ponto está num dos quatro colchetes.
//
// O colchete de cima à esquerda é um L de traço s: o braço vertical, o
// horizontal e o canto de fora arredondado em raioFora. As pontas dos
// braços são retas, cortadas no pixel, e não redondas como no SVG: numa
// ponta redonda de 2 px, que é o traço em 16 px, os dois pixels da ponta
// ficariam a π/4 (79%) — quatro pontas meio apagadas num ícone em que o
// colchete já tem só 4 px de braço.
func (g geometria) noColchete(x, y float64) bool {
	x, y = g.dobra(x, y)
	b, t := g.borda, g.topo
	if x < b || y < t || x >= b+g.braco || y >= t+g.braco {
		return false
	}
	if x >= b+g.s && y >= t+g.s {
		return false // o miolo do L
	}
	// No quadrado do canto, o arredondado: fora do raio de fora é vazio,
	// e dentro do raio de dentro também — o traço acompanha a curva.
	cx, cy := b+g.raioFora, t+g.raioFora
	if x < cx && y < cy {
		d := math.Hypot(x-cx, y-cy)
		if d > g.raioFora {
			return false
		}
		if dentro := g.raioFora - g.s; dentro > 0 && d < dentro {
			return false
		}
	}
	return true
}

// naOnda reporta se o ponto está numa das quatro barras da onda.
func (g geometria) naOnda(x, y float64) bool {
	for _, b := range g.barras {
		meia := b.alt / 2
		if x >= b.x0 && x < b.x0+b.larg && y >= g.tam/2-meia && y < g.tam/2+meia {
			return true
		}
	}
	return false
}

// naPausa reporta se o ponto está numa das duas barras do sinal de pausa.
//
// As pontas são retas, como as da onda: a primeira versão as arredondava, e
// duas barras curtas de ponta redonda, lado a lado numa moldura, viravam um
// par de olhos no PNG.
func (g geometria) naPausa(x, y float64) bool {
	if y < g.tam/2-g.altPausa/2 || y >= g.tam/2+g.altPausa/2 {
		return false
	}
	x0 := (g.tam - 2*g.larguraPausa - g.vaoPausa) / 2
	x1 := x0 + g.larguraPausa + g.vaoPausa
	return (x >= x0 && x < x0+g.larguraPausa) || (x >= x1 && x < x1+g.larguraPausa)
}

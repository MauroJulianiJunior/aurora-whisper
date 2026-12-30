# Marca do Aurora Whisper

O primeiro símbolo, o Pico estourado, foi escolhido em 29-set-2026, entre seis direções desenhadas
sobre a paleta do projeto (verde `#00E676`, preto `#070A09`, off-white `#F5F7F5`, colchetes de
canto arredondados). Sem vermelho: a paleta reserva o vermelho para risco.

Em 21-dez-2026 o Mauro escolheu a **onda**, de quatro barras, para o lugar dele (olhando os
tamanhos reais), e ela entrou em todos os lugares em 30-dez-2026. O `pico-estourado/` continua na
pasta, **substituído**, só como histórico: nada do produto o usa mais.

## Licença de cada pasta

| Pasta | Licença |
|---|---|
| `onda/` | MIT, como o resto do repositório (`LICENSE`). |
| `pico-estourado/` | MIT, como o resto do repositório (`LICENSE`). Substituído pela onda; fica como histórico. |
| `retrato/` | MIT, como o resto do repositório (`LICENSE`). O autor liberou a ilustração da Aurora em 30-set-2026: ela deixou de ser de direitos reservados. |

O mesmo vale para a cópia do desenho que o painel embute (`web/src/Aurora.tsx`). Quem copiar,
modificar ou distribuir qualquer uma das pastas mantém o aviso de copyright da MIT.

| Pasta | Papel | Onde entra |
|---|---|---|
| `onda/` | **Símbolo do sistema** (escolhido em 21-dez-2026, aplicado em 30-dez-2026). Os colchetes da paleta emolduram quatro barras de alturas diferentes (média, a mais alta, alta, a mais baixa): a onda de uma voz. | Ícone da bandeja, ícone do executável e do Setup, ícones do app do celular, favicon, marca no cabeçalho do painel. De 16 a 32 px vale o `mark-small.svg`; de 48 px para cima, o `mark.svg`. |
| `pico-estourado/` | **Substituído pela onda** (29-set-2026 a 30-dez-2026). Os colchetes emolduravam a onda de voz, e uma barra furava a moldura por cima e por baixo. | Nenhum: só histórico. |
| `retrato/` | **A Aurora.** Ilustração plana da persona: franja reta, coque bagunçado, delineado, argola e fones de ouvido no pescoço. Inspirada na persona dela — roqueira, independente. | Dentro do painel, grande, onde ele "fala" com quem usa: estados vazios, "abra pela bandeja", Agent fora do ar. Precisa de uns 80 px ou mais. |

Arquivos de cada pasta:

- `mark.svg` — para fundo escuro (`#070A09`), viewBox 64×64. Na `onda/` ele traz o ladrilho
  arredondado (`rx` 14), como o desenho aprovado; no `pico-estourado/` não trazia.
- `mark-light.svg` — para fundo claro (`#F5F7F5`), sem ladrilho: colchetes verdes e barras pretas.
- `mark-small.svg` — versão para 16–32 px, viewBox 32×32, com o ladrilho (`rx` 7). Todo lado reto
  está em unidade par: a 16 px cada unidade vale meio pixel, e a borda cai em pixel inteiro. Os
  colchetes têm traço 2 (1 px a 16 px) e as quatro barras, traço 4 (2 px), de ponta reta, com 1 px
  de vão entre elas e sem encostar nos colchetes. A bandeja (`tray.PixelsDoIcone`) desenha a mesma
  onda a 16 e a 32 px, ponto a ponto (`TestOnda_OSVGPequenoEAMesmaOnda`).

A ilustração é estilizada e representa a persona Aurora.

## Onde entrou no painel (`web/`)

As marcas vão como SVG inline (componentes React), sem `<img>`: o painel não carrega nada de
fora. São decorativas — o texto ao lado diz tudo —, por isso `aria-hidden` e sem `<title>`.
`web/src/marca.test.tsx` confere, traço a traço, que o desenho e as cores de cada tema são os
destes arquivos; quem mudar um arquivo daqui muda a cópia no painel junto.

| Lugar | Arquivo | Tamanho | Cores |
|---|---|---|---|
| Ícone do executável e do Setup (`cmd/agent/icone_windows_amd64.syso` e `installer/aurora-whisper.ico`) | **Até 32 px** (camadas de 16, 24 e 32): `onda/mark-small.svg`, **com** o ladrilho: o desenho da bandeja (`tray.PixelsDoIcone`, tema escuro) sobre o ladrilho preto arredondado (`rx` 7 de 32). **De 48 px para cima** (48, 64 e 256): `onda/mark.svg`, a origem, também com o ladrilho, desenhado em Go (`cmd/gerarico/ondagrande.go`). Gerados por `cmd/gerarico`, sem imagem de origem: para regenerar, `go run ./cmd/gerarico` da raiz do repositório | 16, 24, 32, 48, 64 e 256 px | as do arquivo: o ladrilho garante contraste no Explorador, no Menu Iniciar e em "Aplicativos", sobre fundo claro e escuro |
| Ícones do app do celular (`web/pwa/icone-192.png`, `icone-512.png`, `icone-maskable-512.png`) | `onda/mark.svg` (o ladrilho, no 192 e no 512). O maskable é o quadrado cheio da cor do ladrilho com a onda grande, sem ladrilho, em 384 px no meio, dentro da zona segura | 192 e 512 px | as do arquivo |
| Aba do navegador (`web/public/favicon.svg`) | `onda/mark-small.svg`, igual, com o ladrilho preto | 16–32 px | as do arquivo: o ladrilho garante contraste em aba clara e escura |
| Cabeçalho do painel, ao lado do nome (`web/src/Marca.tsx`) | `onda/mark-small.svg`, **sem** o ladrilho | 16 px, o da bandeja e da aba: na grade de 32 do desenho, as barras de 4 unidades viram 2 px inteiros (a 24 px viravam 3 px em meio pixel, borrado) | escuro: as de `mark.svg` (verde e off-white); claro: as de `mark-light.svg` (verde vivo e preto). No escuro o ladrilho sumiria no fundo, que é o mesmo preto; no claro seria a coisa mais pesada da barra. |
| Histórico vazio, lixeira vazia e a tela "Abra o painel pela bandeja" (`web/src/Aurora.tsx`, `Aurora`) | `retrato/mark.svg` e `retrato/mark-light.svg` | 96 px (os testes seguram de 80 a 120), sempre sobre um título | escuro: `mark.svg`; claro: `mark-light.svg` |

A Aurora não aparece em "Nada encontrado": ali é a busca respondendo, não o painel falando de si.

Decidido pelo Mauro em 29-set-2026:

- **Um verde só nos colchetes das marcas:** o verde vivo `#00E676`, nos dois temas, como nos
  arquivos claros da paleta do projeto. O `mark-light.svg` de cada pasta (a `onda/` já nasceu
  assim; o `pico-estourado/` trocou o verde profundo por ele). São logo, não controle: o
  traço preto ao lado carrega a forma. O foco e o anel da aba ativa continuam em verde profundo
  no tema claro, porque ali o contraste é funcional.
- **A Aurora pequena saiu da faixa** de Agent fora do ar e de sessão perdida: chamava mais
  atenção que a mensagem, num alerta que a paleta pinta de preto e vermelho. O arquivo
  `retrato/mark-small.svg` continua aqui, sem uso no painel.

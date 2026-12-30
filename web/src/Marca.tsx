// O símbolo do sistema, a "onda": os colchetes do design system emolduram
// quatro barras de alturas diferentes, a segunda a mais alta. O desenho é o de
// docs/marca/onda/mark-small.svg, a versão que lê em tamanho pequeno: as
// barras de ponta reta, com toda borda em pixel inteiro a 16 px (escolhida em
// 21-dez-2026, aplicada em 30-dez-2026; antes era o "pico estourado").
//
// O arquivo vem num ladrilho preto (#070A09), que é o favicon. No
// cabeçalho o ladrilho não entra: no escuro ele some no fundo, que é o
// mesmo preto, e no claro viraria a coisa mais pesada da barra. As cores
// seguem as variantes da própria marca — no escuro as de mark.svg (verde e
// off-white), no claro as de mark-light.svg (verde vivo e preto) — pelos
// tokens --marca-moldura e --marca-traco do index.css. marca.test.tsx
// confere o desenho e as cores contra os arquivos.
//
// 16 px, o tamanho da bandeja e da aba: a grade do desenho é de 32, e as
// barras de 4 unidades viram 2 px inteiros, com o vão de 1 px entre elas. A 24
// px viravam 3 px com as bordas em meio pixel, e a marca saía borrada
// (revisão de 29-set-2026).
export function Marca({ tamanho = 16 }: { tamanho?: number }) {
  return (
    <svg className="marca" width={tamanho} height={tamanho} viewBox="0 0 32 32" aria-hidden="true" focusable="false">
      <path
        className="marca-moldura"
        d="M3 8V6A3 3 0 0 1 6 3H8M24 3H26A3 3 0 0 1 29 6V8M29 24V26A3 3 0 0 1 26 29H24M8 29H6A3 3 0 0 1 3 26V24"
        fill="none"
        strokeWidth="2"
        strokeLinecap="butt"
        strokeLinejoin="round"
      />
      <path className="marca-pico" d="M6 10V22M12 6V26M20 8V24M26 12V20" fill="none" strokeWidth="4" strokeLinecap="butt" />
    </svg>
  )
}

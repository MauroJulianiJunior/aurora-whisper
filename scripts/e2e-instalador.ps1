<#
.SYNOPSIS
  Prova no Windows do CI que o Setup traz os dados do Agent portatil (ADR-018,
  decisao 11, mudada em 31-dez-2026). Roda o Setup de verdade, em modo
  silencioso, contra pastas e credenciais de TESTE.

.DESCRIPTION
  Chamado pelo workflow .github/workflows/instalador-e2e.yml, um cenario por
  passo (os cenarios seguem a ordem A, B, C, D no mesmo runner):

    A  bin\ falso (Run apontando para ele, token nuvem-portatil, banco semeado,
       dicionario, imagem) + base instalada "vazia" (so o que veio de outro
       aparelho). O Setup deve trazer tudo, guardar o que havia, mover o token,
       reapontar o Run e deixar o bin\ identico.
    B  o Agent instalado grava mais um ditado; roda o Setup de novo: nada de
       copiar outra vez, nada sobrescrito, o token e o Run nao sao tocados.
    C  sem portatil e com a base instalada em uso: o Setup instala normal e nao
       mexe em nada.
    D  o sinal (b): o Run NAO aponta para o bin\; o bin\ padrao do projeto
       (C:\Desenvolvimento\aurora-whisper\bin) tem mais itens proprios que a base
       instalada, que tem 2 ditados proprios alem dos que vieram da nuvem. Copia.
    E  o instalado com muito uso proprio (25 ditados) e o bin\ padrao de teste
       (6 itens): NAO copia, nao toca em nada, e o Setup registra o codigo 13.

  So mexe em: pastas dentro de RUNNER_TEMP, a pasta de dados e a do programa do
  proprio Aurora Whisper no perfil do runner, o valor Run\AuroraWhisper e as
  credenciais AuroraWhisper/nuvem, nuvem-portatil e openai (de teste). Nenhum
  Agent e aberto: o Setup so roda o subcomando de trazer os dados.
#>
param(
    [Parameter(Mandatory = $true)] [ValidateSet('A', 'B', 'C', 'D', 'E')] [string]$Cenario,
    [Parameter(Mandatory = $true)] [string]$Setup,
    [Parameter(Mandatory = $true)] [string]$Ajudante
)

$ErrorActionPreference = 'Stop'
$Raiz = Join-Path $env:RUNNER_TEMP 'e2e'
New-Item -ItemType Directory -Force -Path $Raiz | Out-Null
$Bin = Join-Path $Raiz 'bin'
$Dados = Join-Path $env:LOCALAPPDATA 'AuroraWhisper'
$Programa = Join-Path $env:LOCALAPPDATA 'Programs\Aurora Whisper'
$ExeInstalado = Join-Path $Programa 'aurora-whisper-agent.exe'
$PadraoDoProjeto = 'C:\Desenvolvimento\aurora-whisper\bin'
$ChaveRun = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$ChaveAprovados = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
$TokenPortatil = 'token-de-teste-do-portatil-0001'
$TokenInstalado = 'token-de-teste-do-instalado-0002'
$TokenPolish = 'sk-teste-de-polish-0003'

$script:Falhas = @()
function Conferir([bool]$Condicao, [string]$Mensagem) {
    if ($Condicao) { Write-Host ('  ok   ' + $Mensagem) } else { Write-Host ('  FALHA ' + $Mensagem); $script:Falhas += $Mensagem }
}
function Ajudar([string]$Sub, [string]$Arg, [string]$Extra = '') {
    if ($Extra -ne '') { $saida = & $Ajudante $Sub $Arg $Extra } else { $saida = & $Ajudante $Sub $Arg }
    return [pscustomobject]@{ Codigo = $LASTEXITCODE; Saida = ($saida -join "`n") }
}
function Cofre([string]$Sub, [string]$Alvo, [string]$Token) {
    $env:E2E_TOKEN = $Token
    try { return (Ajudar $Sub $Alvo).Codigo } finally { Remove-Item Env:\E2E_TOKEN -ErrorAction SilentlyContinue }
}
function Hash([string]$Arquivo) { return (Get-FileHash -LiteralPath $Arquivo -Algorithm SHA256).Hash.ToLowerInvariant() }
function Run() { return (Get-ItemProperty -Path $ChaveRun -Name AuroraWhisper -ErrorAction SilentlyContinue).AuroraWhisper }
function Aprovados() {
    $p = Get-ItemProperty -Path $ChaveAprovados -Name AuroraWhisper -ErrorAction SilentlyContinue
    if ($p) { return ($p.AuroraWhisper -join ',') } else { return '' }
}

# Cria a chave do registro SO quando ela falta (o runner do CI nao tem
# HKCU\...\Run nem StartupApproved\Run). Nunca New-Item -Force numa chave que ja
# existe: isso a recria vazia, apagando os valores dos outros programas.
function GarantirChave([string]$Chave) {
    if (-not (Test-Path -Path $Chave)) { New-Item -Path $Chave -Force | Out-Null }
}
# Grava SO o valor Run\AuroraWhisper (criando a chave Run, se faltar).
function GravarRun([string]$Valor) {
    GarantirChave $ChaveRun
    New-ItemProperty -Path $ChaveRun -Name AuroraWhisper -PropertyType String -Force -Value $Valor | Out-Null
}

# Volta tudo ao que uma maquina sem o Aurora Whisper teria (so as pastas e chaves de teste).
function Limpar() {
    Remove-Item -LiteralPath $Dados -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $Bin -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath 'C:\Desenvolvimento\aurora-whisper' -Recurse -Force -ErrorAction SilentlyContinue
    Remove-ItemProperty -Path $ChaveRun -Name AuroraWhisper -ErrorAction SilentlyContinue
    Remove-ItemProperty -Path $ChaveAprovados -Name AuroraWhisper -ErrorAction SilentlyContinue
    foreach ($alvo in 'nuvem', 'nuvem-portatil', 'openai') { [void](Cofre 'cofre-apagar' $alvo '') }
}

function RodarOSetup([string]$Nome) {
    $log = Join-Path $Raiz ('setup-' + $Nome + '.log')
    Remove-Item -LiteralPath $log -Force -ErrorAction SilentlyContinue
    $p = Start-Process -FilePath $Setup -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', ('/LOG="' + $log + '"')) -Wait -PassThru
    Conferir ($p.ExitCode -eq 0) ('o Setup terminou com codigo 0 (veio ' + $p.ExitCode + ')')
    Conferir (Test-Path -LiteralPath $ExeInstalado) 'o Agent foi instalado'
    return (Get-Content -LiteralPath $log -Raw)
}

function BackupsDe([string]$Padrao) { return ,@(Get-ChildItem -LiteralPath $Dados -Filter $Padrao -Force -ErrorAction SilentlyContinue) }

function ConferirOsDadosDoPortatil([string]$LogDoSetup, [string]$Sinal) {
    Conferir ($LogDoSetup -match 'codigo de saida 10\.') 'o Setup registrou o codigo de saida 10 (trouxe os dados)'
    $c = Ajudar 'contar' (Join-Path $Dados 'historico.db')
    Conferir ($c.Saida -eq 'ditados=4 notas=2 imagens=1 marca=portatil preferencia=PREF-DO-PORTATIL integridade=ok') ('o banco instalado e o do portatil, integro: ' + $c.Saida)
    Conferir ((Hash (Join-Path $Dados 'dicionario.json')) -eq (Hash (Join-Path $Bin 'dicionario.json'))) 'o dicionario e igual ao do portatil'
    Conferir ((Get-Content -Raw -LiteralPath (Join-Path $Dados 'notas-imagens\img-portatil-1.jpg')) -eq (Get-Content -Raw -LiteralPath (Join-Path $Bin 'notas-imagens\img-portatil-1.jpg'))) 'a imagem da nota veio'
    Conferir (-not (Test-Path -LiteralPath (Join-Path $Dados 'notas-imagens\imagem-da-nuvem.jpg'))) 'a imagem antiga do instalado nao ficou na pasta nova'
    Conferir (Test-Path -LiteralPath (Join-Path $Dados 'historico.db.antes-do-dono-20261001-000000.db')) 'a copia de seguranca do portatil veio'
    Conferir (-not (Test-Path -LiteralPath (Join-Path $Dados 'whisper-server.log'))) 'os logs do portatil nao vieram'
    Conferir (-not (Test-Path -LiteralPath (Join-Path $Dados 'portatil'))) 'o marcador portatil nao veio'

    $marca = Get-Content -Raw -LiteralPath (Join-Path $Dados 'portatil-trazido.json') | ConvertFrom-Json
    Conferir ($marca.sha256_do_banco -eq (Hash (Join-Path $Dados 'historico.db'))) 'o registro da copia tem o hash do banco copiado'
    Conferir ($marca.sinal -eq $Sinal) ('o registro diz o sinal ' + $Sinal)
    Conferir ($marca.ditados -eq 3 -and $marca.notas -eq 2) 'o registro tem as contagens (3 ditados ativos, 2 notas)'
    Conferir ((Get-Content -Raw -LiteralPath (Join-Path $Dados 'portatil-trazido.json')) -notmatch [regex]::Escape($env:USERNAME)) 'o registro nao leva o nome de usuario'

    $log = Get-Content -Raw -LiteralPath (Join-Path $Dados 'agent.log')
    Conferir ($log -match 'trazer:') 'o agent.log tem as linhas do trazer'
    Conferir ($log -notmatch [regex]::Escape($env:USERNAME)) 'o agent.log nao leva o nome de usuario nem caminho'
    foreach ($t in $TokenPortatil, $TokenInstalado, $TokenPolish) { Conferir ($log -notmatch [regex]::Escape($t)) 'o agent.log nao leva token' }
}

switch ($Cenario) {
    'A' {
        Write-Host '== Cenario A: o portatil (sinal a) e uma base instalada vazia =='
        Limpar
        [void](Ajudar 'semear-portatil' $Bin)
        [void](Ajudar 'semear-instalado' $Dados)
        GravarRun ('"' + (Join-Path $Bin 'aurora-whisper-agent.exe') + '"')
        # O Windows tinha DESLIGADO o item: o estado tem de sobreviver ao reapontar.
        GarantirChave $ChaveAprovados
        New-ItemProperty -Path $ChaveAprovados -Name AuroraWhisper -PropertyType Binary -Force -Value ([byte[]](3, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8)) | Out-Null
        $aprovadosAntes = Aprovados
        [void](Cofre 'cofre-gravar' 'nuvem-portatil' $TokenPortatil)
        [void](Cofre 'cofre-gravar' 'nuvem' $TokenInstalado)
        [void](Cofre 'cofre-gravar' 'openai' $TokenPolish)
        $hashBin = (Ajudar 'hash-arvore' $Bin).Saida
        $hashBancoAntigo = Hash (Join-Path $Dados 'historico.db')

        $logDoSetup = RodarOSetup 'A'
        ConferirOsDadosDoPortatil $logDoSetup 'run'

        # O que havia foi guardado, com data, e e o que havia.
        $bk = BackupsDe 'historico.db.antes-da-copia-*.db'
        Conferir ($bk.Count -eq 1) 'ha uma copia historico.db.antes-da-copia-AAAAMMDD-HHMMSS.db'
        if ($bk.Count -eq 1) {
            Conferir ($bk[0].Name -match '^historico\.db\.antes-da-copia-\d{8}-\d{6}\.db$') 'o nome da copia segue o padrao com data'
            Conferir ((Hash $bk[0].FullName) -eq $hashBancoAntigo) 'a copia e identica a base instalada antiga (byte a byte)'
            Conferir ((Ajudar 'contar' $bk[0].FullName).Saida -eq 'ditados=3 notas=1 imagens=0 marca=instalada-vazia preferencia=PREF-DO-INSTALADO integridade=ok') 'a copia tem os ditados e a nota que desceram da nuvem'
        }
        Conferir ((BackupsDe 'dicionario.json.antes-da-copia-*.json').Count -eq 1) 'o dicionario antigo foi guardado'
        $pastaImg = BackupsDe 'notas-imagens.antes-da-copia-*'
        Conferir (($pastaImg.Count -eq 1) -and (Test-Path -LiteralPath (Join-Path $pastaImg[0].FullName 'imagem-da-nuvem.jpg'))) 'as imagens antigas foram guardadas'

        # Nuvem: o token do portatil passou para o alvo instalado (o instalado antigo foi substituido).
        Conferir ((Cofre 'cofre-conferir' 'nuvem' $TokenPortatil) -eq 0) 'AuroraWhisper/nuvem agora vale o token do portatil'
        Conferir ((Cofre 'cofre-ausente' 'nuvem-portatil' '') -eq 0) 'AuroraWhisper/nuvem-portatil foi apagado'
        Conferir ((Cofre 'cofre-conferir' 'openai' $TokenPolish) -eq 0) 'a chave do Polish nao foi tocada'
        Conferir ($logDoSetup -notmatch [regex]::Escape($TokenPortatil)) 'o log do Setup nao leva o token'

        # Inicio com o Windows.
        Conferir ((Run) -eq ('"' + $ExeInstalado + '"')) 'o Run aponta para o executavel instalado'
        Conferir ((Aprovados) -eq $aprovadosAntes) 'o StartupApproved (desligado pelo Windows) ficou como estava'

        Conferir (((Ajudar 'hash-arvore' $Bin).Saida) -eq $hashBin) 'o conteudo do bin\ ficou identico (hash antes e depois)'
        Conferir (-not ((Get-ChildItem -LiteralPath $Dados -Force | Where-Object { $_.Name -like '.trazer-*' }))) 'nenhuma pasta de preparo sobrou'
    }
    'B' {
        Write-Host '== Cenario B: rodar o Setup de novo =='
        # O Agent instalado gravou mais um ditado depois da copia.
        [void](Ajudar 'acrescentar' $Dados)
        # E alguem religou o portatil: nada disso pode ser desfeito pelo Setup.
        GravarRun ('"' + (Join-Path $Bin 'aurora-whisper-agent.exe') + '"')
        [void](Cofre 'cofre-gravar' 'nuvem-portatil' $TokenPortatil)
        $antes = [ordered]@{
            banco = Hash (Join-Path $Dados 'historico.db'); dic = Hash (Join-Path $Dados 'dicionario.json')
            marca = Hash (Join-Path $Dados 'portatil-trazido.json')
            imagens = (Ajudar 'hash-arvore' (Join-Path $Dados 'notas-imagens')).Saida
            copias = ((Get-ChildItem -LiteralPath $Dados -Force | Where-Object { $_.Name -like '*antes-da-copia*' } | ForEach-Object { $_.Name } | Sort-Object) -join '|')
        }
        $hashBin = (Ajudar 'hash-arvore' $Bin).Saida

        $logDoSetup = RodarOSetup 'B'
        Conferir ($logDoSetup -match 'codigo de saida 0\.') 'o Setup registrou o codigo de saida 0 (nada a fazer)'
        Conferir ((Ajudar 'contar' (Join-Path $Dados 'historico.db')).Saida -eq 'ditados=5 notas=2 imagens=1 marca=portatil preferencia=PREF-DO-PORTATIL integridade=ok') 'o banco ainda tem os 4 ditados do portatil e o que o instalado gravou depois'
        Conferir ($antes.banco -eq (Hash (Join-Path $Dados 'historico.db'))) 'o banco instalado nao foi tocado pela segunda rodada'
        Conferir ($antes.dic -eq (Hash (Join-Path $Dados 'dicionario.json'))) 'o dicionario nao foi tocado'
        Conferir ($antes.marca -eq (Hash (Join-Path $Dados 'portatil-trazido.json'))) 'o registro da copia nao foi reescrito'
        Conferir ($antes.imagens -eq (Ajudar 'hash-arvore' (Join-Path $Dados 'notas-imagens')).Saida) 'as imagens nao foram tocadas'
        $depoisCopias = ((Get-ChildItem -LiteralPath $Dados -Force | Where-Object { $_.Name -like '*antes-da-copia*' } | ForEach-Object { $_.Name } | Sort-Object) -join '|')
        Conferir ($antes.copias -eq $depoisCopias) 'nenhuma copia nova com data foi criada'
        Conferir ((Cofre 'cofre-conferir' 'nuvem-portatil' $TokenPortatil) -eq 0) 'o token do portatil religado nao foi mexido'
        Conferir ((Run) -eq ('"' + (Join-Path $Bin 'aurora-whisper-agent.exe') + '"')) 'o Run nao foi reapontado outra vez'
        Conferir (((Ajudar 'hash-arvore' $Bin).Saida) -eq $hashBin) 'o bin\ continua identico'
    }
    'C' {
        Write-Host '== Cenario C: sem portatil =='
        Limpar
        [void](Ajudar 'semear-instalado' $Dados)
        [void](Ajudar 'acrescentar' $Dados)   # a base instalada tem uso proprio
        GravarRun ('"' + $ExeInstalado + '"')
        [void](Cofre 'cofre-gravar' 'nuvem' $TokenInstalado)
        $antes = [ordered]@{ banco = Hash (Join-Path $Dados 'historico.db'); dic = Hash (Join-Path $Dados 'dicionario.json')
            imagens = (Ajudar 'hash-arvore' (Join-Path $Dados 'notas-imagens')).Saida; run = Run }

        $logDoSetup = RodarOSetup 'C'
        Conferir ($logDoSetup -match 'codigo de saida 0\.') 'o Setup registrou o codigo de saida 0 (nada a fazer)'
        Conferir ($antes.banco -eq (Hash (Join-Path $Dados 'historico.db'))) 'o banco instalado nao foi tocado'
        Conferir ($antes.dic -eq (Hash (Join-Path $Dados 'dicionario.json'))) 'o dicionario nao foi tocado'
        Conferir ($antes.imagens -eq (Ajudar 'hash-arvore' (Join-Path $Dados 'notas-imagens')).Saida) 'as imagens nao foram tocadas'
        Conferir (-not (Test-Path -LiteralPath (Join-Path $Dados 'portatil-trazido.json'))) 'nao ha registro de copia'
        Conferir (@(Get-ChildItem -LiteralPath $Dados -Force | Where-Object { $_.Name -like '*antes-da-copia*' -or $_.Name -like '.trazer-*' }).Count -eq 0) 'nao ha copia com data nem pasta de preparo'
        Conferir ((Run) -eq $antes.run) 'o Run nao mudou'
        Conferir ((Cofre 'cofre-conferir' 'nuvem' $TokenInstalado) -eq 0) 'o token instalado nao mudou'
        Conferir ((Cofre 'cofre-ausente' 'nuvem-portatil' '') -eq 0) 'nao surgiu token de portatil'
    }
    'D' {
        Write-Host '== Cenario D: o sinal (b), o bin\ padrao do projeto, e a base instalada com 2 ditados proprios =='
        Limpar
        [void](Ajudar 'semear-portatil' $PadraoDoProjeto)
        [void](Ajudar 'semear-instalado' $Dados)
        [void](Ajudar 'proprios' $Dados '2')
        # O Run existe, mas aponta para o PROPRIO instalado: nao e o sinal (a).
        GravarRun ('"' + $ExeInstalado + '"')
        $Bin = $PadraoDoProjeto
        $hashBin = (Ajudar 'hash-arvore' $Bin).Saida
        $hashBancoAntigo = Hash (Join-Path $Dados 'historico.db')
        $logDoSetup = RodarOSetup 'D'
        ConferirOsDadosDoPortatil $logDoSetup 'padrao'
        $bk = BackupsDe 'historico.db.antes-da-copia-*.db'
        Conferir (($bk.Count -eq 1) -and ((Hash $bk[0].FullName) -eq $hashBancoAntigo)) 'a base instalada (com os 2 ditados proprios) ficou guardada, identica'
        if ($bk.Count -eq 1) {
            Conferir ((Ajudar 'contar' $bk[0].FullName).Saida -eq 'ditados=5 notas=1 imagens=0 marca=instalada-vazia preferencia=PREF-DO-INSTALADO integridade=ok') 'a copia guardada tem os 3 da nuvem e os 2 proprios'
        }
        Conferir ((Run) -eq ('"' + $ExeInstalado + '"')) 'o Run continua apontando para o instalado'
        Conferir (((Ajudar 'hash-arvore' $Bin).Saida) -eq $hashBin) 'o bin\ padrao ficou identico'
        Remove-Item -LiteralPath 'C:\Desenvolvimento\aurora-whisper' -Recurse -Force -ErrorAction SilentlyContinue
    }
    'E' {
        Write-Host '== Cenario E: o instalado com muito uso proprio NAO e copiado =='
        Limpar
        [void](Ajudar 'semear-portatil' $PadraoDoProjeto)
        [void](Ajudar 'semear-instalado' $Dados)
        [void](Ajudar 'proprios' $Dados '25')
        GravarRun ('"' + $ExeInstalado + '"')
        [void](Cofre 'cofre-gravar' 'nuvem' $TokenInstalado)
        $antes = [ordered]@{ banco = Hash (Join-Path $Dados 'historico.db'); dic = Hash (Join-Path $Dados 'dicionario.json')
            imagens = (Ajudar 'hash-arvore' (Join-Path $Dados 'notas-imagens')).Saida; run = Run }
        $hashBin = (Ajudar 'hash-arvore' $PadraoDoProjeto).Saida
        $logDoSetup = RodarOSetup 'E'
        Conferir ($logDoSetup -match 'codigo de saida 13\.') 'o Setup registrou o codigo de saida 13 (achou e nao copiou)'
        Conferir ($antes.banco -eq (Hash (Join-Path $Dados 'historico.db'))) 'o banco instalado nao foi tocado'
        Conferir ($antes.dic -eq (Hash (Join-Path $Dados 'dicionario.json'))) 'o dicionario nao foi tocado'
        Conferir ($antes.imagens -eq (Ajudar 'hash-arvore' (Join-Path $Dados 'notas-imagens')).Saida) 'as imagens nao foram tocadas'
        Conferir (-not (Test-Path -LiteralPath (Join-Path $Dados 'portatil-trazido.json'))) 'nao ha registro de copia'
        Conferir (@(Get-ChildItem -LiteralPath $Dados -Force | Where-Object { $_.Name -like '*antes-da-copia*' -or $_.Name -like '.trazer-*' }).Count -eq 0) 'nao ha copia com data nem pasta de preparo'
        Conferir ((Run) -eq $antes.run) 'o Run nao mudou'
        Conferir ((Cofre 'cofre-conferir' 'nuvem' $TokenInstalado) -eq 0) 'o token instalado nao mudou'
        Conferir (((Ajudar 'hash-arvore' $PadraoDoProjeto).Saida) -eq $hashBin) 'o bin\ padrao ficou identico'
        Remove-Item -LiteralPath 'C:\Desenvolvimento\aurora-whisper' -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Copy-Item -LiteralPath (Join-Path $Raiz ('setup-' + $Cenario + '.log')) -Destination (Join-Path $Raiz ('saida-setup-' + $Cenario + '.log')) -ErrorAction SilentlyContinue
if ($script:Falhas.Count -gt 0) {
    Write-Host ''
    Write-Host ('O cenario ' + $Cenario + ' falhou em ' + $script:Falhas.Count + ' conferencia(s):')
    $script:Falhas | ForEach-Object { Write-Host ('  - ' + $_) }
    exit 1
}
Write-Host ('Cenario ' + $Cenario + ': tudo conferido.')

# FBT Input Control

Mostra na live o teclado, o mouse e o controle do **PC de jogos** no OBS do **PC de stream**, pela rede local. Feito para quem transmite com dois PCs.

![Teclado, mouse e controle](imagens/conjunto.png)

## Baixar

**[FBT-Input-Control.zip](https://github.com/FabetaGames/FBT-Input-Control/releases/latest/download/FBT-Input-Control.zip)** (Windows 10/11, 64 bits). Outras versões em [Releases](https://github.com/FabetaGames/FBT-Input-Control/releases). No PC de stream não se instala nada.

## Como usar

1. **No PC de jogos**, extraia o zip e abra o `FBT Input Control.exe`. O executável não é assinado: se o Windows avisar, clique em *Mais informações → Executar assim mesmo*. No Firewall, permita em redes **privadas**.
2. O programa fica na **bandeja**, ao lado do relógio. Clique no ícone para abrir o painel, escolha o visual e copie o endereço.
3. **No PC de stream**, no OBS: *Fontes → + → Navegador*, cole o endereço, 1000 × 400. O fundo já é transparente.

Para posicionar cada peça separadamente, use uma fonte por endereço, com `/teclado`, `/mouse` ou `/controle` no final.

> **Senhas:** o que aparece na animação aparece na live. **Ctrl+Shift+F12** pausa e retoma. Só as teclas do layout escolhido saem do PC de jogos. O tráfego não é criptografado, então não use em rede pública nem divulgue o endereço.

## Recursos

- Teclado: WASD, metade esquerda ou completo (ABNT2 e US)
- Mouse: botões, laterais, roda e direção do movimento, em cinza, preto ou branco
- Controles: Xbox, PS5 e Switch Pro, com detecção automática (o PS4 usa o desenho do PS5)
- O controle some da tela quando está desligado (opcional)
- Analógicos com seta de direção e gatilhos proporcionais à força
- Cor, tema e atraso ajustável para casar com a placa de captura

![Analógicos](imagens/analogicos.gif)

| Xbox | PS5 | Switch Pro |
|---|---|---|
| ![Xbox](imagens/xbox.png) | ![PS5](imagens/ps5.png) | ![Switch Pro](imagens/switch.png) |

Problemas comuns estão no [LEIA-ME.txt](LEIA-ME.txt).

## Situação dos testes

Teclado, mouse, pausa e bandeja foram testados no Wine. A leitura dos controles só foi testada com dados simulados. O programa usa Raw Input e XInput, sem hooks nem injeção, mas nenhum anti-cheat o aprovou oficialmente.

## Desenvolvimento

Para usar, baixe o zip pronto; não é preciso compilar. Para publicar uma versão, atualize o `NOTAS.md`, abra *Actions → Release → Run workflow* e informe a versão (ou envie uma tag `vX.Y.Z`). O GitHub testa, compila e publica o zip sozinho.

Para compilar à mão, com o [Go](https://go.dev/dl/) 1.24 ou mais novo, no Windows:

```
go build -ldflags "-H windowsgui" -o "FBT Input Control.exe" .
```

- `web/`: animação e painel
- `tools/gerar-controles.js`: gera `web/pads/` a partir de `arte-original/` (precisa de Node e Playwright)
- `winres/`: ícones e dados do executável, já compilados em `rsrc_windows_amd64.syso`

## Créditos

Desenhos dos controles baseados no [Gamepad Asset Pack](https://github.com/AL2009man/Gamepad-Asset-Pack), de Al. Lopez, [licença MIT](tools/LICENSE-Gamepad-Asset-Pack.txt). Xbox, PlayStation e Nintendo Switch são marcas de seus donos; este projeto não tem ligação com eles.

## Licença

[MIT](LICENSE)

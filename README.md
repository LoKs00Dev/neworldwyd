# NeworldWYD

Servidor aberto de **WYD (With Your Destiny)** reescrito em **Go**, compatível com o cliente
**`WYD.exe` 7662 sem modificação** (protocolo 7640).

[![CI](https://github.com/LoKs00Dev/neworldwyd/actions/workflows/ci.yml/badge.svg)](https://github.com/LoKs00Dev/neworldwyd/actions/workflows/ci.yml)

Mantido por **LoKs00Dev**. Créditos e origem do projeto estão em [CREDITS.md](CREDITS.md).

## Estrutura

```
tmserver/      servidor do jogo (protocolo CPSock, mundo em memória)
dbserver/      persistência em PostgreSQL via gRPC
binserver/     billing via gRPC
webserver/     web-api gRPC para o portal (cadastro, ranking, loja, admin)
internal/      pacotes compartilhados (store, migrations, domain, secret, secure)
api/           contratos gRPC (.proto + código gerado)
tools/         utilitários de desenvolvimento (ex.: portstat)
Release/       conteúdo do jogo carregado no boot (itens, NPCs, mapas, taxas)
Source/        servidor legado em C++ usado como referência do port
docs/          arquitetura, comandos do jogo e engenharia reversa (docs/migration)
scripts/       scripts de desenvolvimento (run-local, certificados, e2e)
```

Os detalhes de arquitetura, regras e convenções estão em [docs/ARQUITETURA.md](docs/ARQUITETURA.md).

## Serviços

| Serviço | Porta | Função |
|---|---|---|
| tmServer | `8281` jogo, `80` status | Servidor do jogo, dono de todo o estado do mundo |
| dbServer | `7514` | Persistência PostgreSQL (`api/db/v1`) |
| binServer | `3000` | Billing (`api/bin/v1`) |
| webServer | `7600` | Web-api para o portal (`api/web/v1`) |

## Como rodar

Requisitos: Go 1.26 e Docker com docker compose.

```bash
cp .env.example .env   # ajuste as senhas
make run               # só o tmserver, sem persistência: teste rápido do protocolo
make run-local         # stack completa via docker compose + conta test/test123
make test              # go test -race -cover ./...
```

`make run-local` mostra o IP e a porta para apontar o cliente. A conta começa sem personagens.

## Progresso do port

Para ver quanto do servidor C++ legado já foi portado para Go:

```bash
make port-status                  # resumo por módulo
make port-status ARGS="-files"    # percentual por arquivo
make port-status ARGS="-missing"  # o que ainda falta portar
```

O que já funciona e o que falta está em [docs/STATUS.md](docs/STATUS.md).

O cálculo usa as citações `Arquivo.cpp:linha` dos comentários Go. Veja a seção "Progresso do port" em
[docs/ARQUITETURA.md](docs/ARQUITETURA.md).

## Conectar o cliente

1. Suba a stack com `make run-local` e anote o IP e a porta (padrão `8281`).
2. Gere um `serverlist.bin` apontando para esse IP com um editor de serverlist (não incluso).
3. Faça backup do `serverlist.bin` do cliente e troque pelo novo.
4. Abra o `WYD.exe`, entre com `test` / `test123` e crie um personagem.

O cliente consulta o status na porta HTTP `80` e conecta ao jogo na porta TCP `8281`. Libere as duas no
firewall quando o cliente estiver em outra máquina.

Este repositório não distribui o cliente. Use uma cópia de fonte confiável e verifique os executáveis
com antivírus.

## Contribuindo

1. Leia [docs/ARQUITETURA.md](docs/ARQUITETURA.md), principalmente a regra do loop de dono único.
2. Ao portar código do C++, cite a origem no comentário (`// Server.cpp:120-140`). Isso alimenta o
   `make port-status`.
3. Antes de abrir o PR, rode `make fmt vet test`.

## Licença

GPL-2.0. Veja [LICENSE](LICENSE) e [CREDITS.md](CREDITS.md).

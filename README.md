<div align="center">

# NeworldWYD

**Servidor aberto de WYD (With Your Destiny) reescrito em Go**

Compatível com o cliente **`WYD.exe` 7662 sem modificação** (protocolo 7640)

[![CI](https://github.com/LoKs00Dev/neworldwyd/actions/workflows/ci.yml/badge.svg)](https://github.com/LoKs00Dev/neworldwyd/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-pgx%20v5-4169E1?logo=postgresql&logoColor=white)
![Licença](https://img.shields.io/badge/licen%C3%A7a-GPL--2.0-blue)

Mantido por **[LoKs00Dev](https://github.com/LoKs00Dev)**

[Status completo](docs/STATUS.md) · [Arquitetura](docs/ARQUITETURA.md) · [Comandos do jogo](docs/game.md) · [Créditos](CREDITS.md)

</div>

---

## Sobre

O NeworldWYD reescreve do zero, em Go, o servidor do WYD, que originalmente era em C++ (W2PP). O
objetivo é rodar com o cliente oficial sem nenhum patch, mantendo as regras do jogo idênticas ao
servidor original: drops, refinos, combate e eventos.

- **Moderno:** microsserviços em Go, PostgreSQL, gRPC com mTLS e Docker.
- **Seguro:** senhas com argon2id e um loop de jogo de dono único, sem locks, que impede duplicação
  de itens.
- **Fiel:** RNG idêntico ao do servidor original e protocolo byte a byte.
- **Medido:** o progresso do port é calculado automaticamente a partir do código.

## Progresso do port

Percentual do servidor legado em C++ que já tem equivalente em Go:

<!-- port-status:start -->
| Módulo legado | Progresso | % | Linhas portadas |
|---|---|---:|---:|
| TMSrv | `[####################]` | 100.0% | 42446 / 42446 |
| Raiz (Basedef, CPSock) | `[####################]` | 100.0% | 6392 / 6392 |
| DBSrv | `[####################]` | 100.0% | 2244 / 2244 |
| BISrv | `[####################]` | 100.0% | 23 / 23 |
| **TOTAL** | `[####################]` | **100.0%** | 51105 / 51105 |

Fora da conta: 11310 linhas do legado sem nada a portar (janela do Windows, logs, ferramentas, código morto, substituído pelo desenho novo). Motivo de cada item em `tools/portstat/excluded.txt`.
<!-- port-status:end -->

> DBSrv e BISrv aparecem baixos por desenho: o banco em arquivos virou PostgreSQL e o billing virou
> um gate gRPC simples, ou seja, foram substituídos e não portados linha a linha. Atualize esta tabela
> com `make port-status-docs`.

## O que já funciona

| Área | Sistemas |
|---|---|
| **Conta e personagem** | Login, senha numérica, criação, seleção, relogin, classes, pontos, salvamento |
| **Mundo** | Movimento, visão, teleportes, portões, spawn e IA de mobs, invocações, clima, montarias |
| **Combate** | Físico e mágico, skills, crítico, buffs e debuffs, PK, duelo, EXP e perda de EXP |
| **Itens** | Inventário, baú (com overflow), loot, cristais de extração, itens no chão, lojas, loja pessoal, troca, refino, composições (Odin, Lindy, Ehre) |
| **Social** | Chat, party, `/summon`, `/online`, guild (medalhas, fama, sub-nomes, zonas, aliança), guerra de guild, reinos e contratos, imposto das cidades |
| **Eventos** | Coliseu de Azran, Guerra de Castelos (Noatum), Guerra de Torres, Kefra, Nightmare, Pista de Runas, Campo de Treino, Lan House, Natal, sorteio, eventos de drop global, vinhas, Nyerds |
| **Evoluções** | Arch, Celestial, Sub Celestial, Circle, Soul do Mortal, coroa e dragões do reino |
| **Administração** | Comandos de GM (kick, ban, item, spawn, noatum, eventos, Dragão Dourado…) e painéis web de NPCs, mobs, drops e eventos |
| **Web-api** | Cadastro, login web, rankings, recompensa diária, loja de doação e faturamento |

A lista detalhada está em **[docs/STATUS.md](docs/STATUS.md)**.

## O que falta

- **`/crias`:** a fonte legada não tem a coordenada do drop.

As regras do DBSrv legado foram revisadas em 26/12/2026, e as diferenças de jogo achadas foram corrigidas.

Para a lista completa função por função, rode `make port-status ARGS="-missing"`.

## Arquitetura

```
             cliente WYD.exe 7662
                     │  CPSock (protocolo legado)
                     ▼
              ┌──────────────┐   gRPC   ┌──────────────┐
              │   tmServer   │─────────▶│   dbServer   │──▶ PostgreSQL
              │ :8281 / :80  │          │    :7514     │
              └──────┬───────┘          └──────────────┘
                     │ gRPC                    ▲
                     ▼                         │
              ┌──────────────┐          ┌──────┴───────┐
              │  binServer   │          │  webServer   │◀── portal web
              │    :3000     │          │    :7600     │
              └──────────────┘          └──────────────┘
```

| Pasta | Conteúdo |
|---|---|
| `tmserver/` | Servidor do jogo: protocolo, mundo em memória, handlers |
| `dbserver/` | Persistência PostgreSQL e importador de contas legadas |
| `binserver/` | Billing |
| `webserver/` | Web-api do portal |
| `internal/` | Pacotes compartilhados: store, migrations, domain, secret, secure |
| `api/` | Contratos gRPC |
| `tools/` | `portstat`, o medidor do port |
| `Release/` | Conteúdo do jogo: itens, NPCs, mapas, taxas |
| `Source/` | Servidor legado em C++, usado como referência |
| `docs/` | Arquitetura, status, comandos e engenharia reversa (`docs/migration`) |

## Como rodar

Requisitos: Go 1.26 e Docker com docker compose.

```bash
cp .env.example .env    # ajuste as senhas
make run                # só o tmserver, sem persistência
make run-local          # stack completa + conta test/test123
make test               # testes com -race
make port-status        # progresso do port no terminal
make port-status-docs   # atualiza a tabela de progresso deste README e do STATUS
```

### Conectar o cliente

1. Suba a stack com `make run-local` e anote o IP e a porta (padrão `8281`).
2. Gere um `serverlist.bin` apontando para esse IP com um editor de serverlist (não incluso).
3. Faça backup do `serverlist.bin` do cliente e troque pelo novo.
4. Abra o `WYD.exe`, entre com `test` / `test123` e crie um personagem.

Libere as portas TCP `8281` (jogo) e `80` (status) no firewall quando o cliente estiver em outra
máquina. Este repositório não distribui o cliente.

## Contribuindo

1. Leia [docs/ARQUITETURA.md](docs/ARQUITETURA.md), principalmente a regra do loop de dono único.
2. Ao portar do C++, cite a origem no comentário (`// Server.cpp:120-140`). Isso alimenta o medidor.
3. Antes do PR, rode `make fmt vet test`.

## Licença

GPL-2.0. Veja [LICENSE](LICENSE) e [CREDITS.md](CREDITS.md).

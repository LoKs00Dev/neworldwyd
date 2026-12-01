# Arquitetura do NeworldWYD

Reescrita completa em **Go** do servidor do WYD (With Your Destiny). O alvo é o cliente
**`WYD.exe` 7662 sem modificação**, que usa o protocolo `ClientVersion` **7640**.

- `Source/` tem o servidor legado em C++ usado como referência.
- `Release/` tem o conteúdo do jogo: itens, NPCs, mapas e taxas.
- `tmserver/`, `dbserver/`, `binserver/` e `webserver/` têm os serviços novos em Go.

Antes de mudar protocolo, formato de arquivo ou regra de jogo, leia `docs/migration/`. Esses documentos
citam a evidência no formato `Arquivo.cpp:linha` e marcam pontos não confirmados como **UNVERIFIED**.

Module Go: `github.com/LoKs00Dev/neworldwyd` (Go 1.26, alvo Linux/Docker).

## Comandos

```bash
make build          # go build ./...
make binaries       # gera os binários de cada serviço em bin/
make test           # go test -race -cover ./...
make lint           # golangci-lint run (v2)
make vet            # go vet ./...
make fmt            # gofmt + goimports
make vuln           # govulncheck ./...
make proto          # regera o gRPC a partir de api/*.proto (precisa de protoc)
make certs          # gera certificados mTLS de desenvolvimento em ./certs
make port-status    # % do C++ legado já portado para Go (ver tools/portstat)
```

Um teste ou pacote específico:

```bash
go test -run TestChecksum ./tmserver/internal/protocol
go test -race ./tmserver/internal/world
go test -tags=integration ./internal/store/...   # testes de integração precisam de PostgreSQL
```

Subir o ambiente:

```bash
make run            # só o tmserver, sem persistência — teste rápido do protocolo
make run-local      # stack completa via docker compose + cria a conta test/test123
docker compose up --build
docker compose -f docker-compose.yaml -f docker-compose.mtls.yaml up --build   # com mTLS (rode make certs antes)
```

## Serviços

Só a conexão cliente↔tmServer usa o protocolo legado. Os links internos usam gRPC, com mTLS opcional.

| Serviço | Porta | Função |
|---|---|---|
| **tmServer** (`tmserver/`) | `8281` jogo, `80` status | Servidor do jogo. Fala o protocolo **CPSock** e é dono de todo o estado do mundo em memória. A página de status (`serv00.htm`) é servida por HTTP na porta 80, porque o cliente consulta o status antes de abrir a conexão de jogo. |
| **dbServer** (`dbserver/`) | `7514` | Persistência via gRPC (`api/db/v1`) em PostgreSQL (pgx v5). Subcomandos: `serve`, `convert` (importa contas legadas) e `seed-account` (cria conta de teste). |
| **binServer** (`binserver/`) | `3000` | Controle de billing via gRPC (`api/bin/v1`). |
| **webServer** (`webserver/`) | `7600` | Web-api gRPC (`api/web/v1`) usada pelo portal: cadastro, login web, ranking, loja e painéis de admin. |

O webServer **nunca escreve estado de personagem ao vivo**. Itens e recompensas vão para uma
`delivery_queue` que o tmServer consome. Veja `docs/migration/web-platform-plan.md`.

A montagem de cada serviço fica em `cmd/<svc>/main.go`: flags, logs, clientes gRPC, listeners e
desligamento gracioso. O tmServer funciona sem dependências: sem `-dbserver` usa persistência vazia, e
sem `-binserver` o billing libera tudo.

### Pacotes compartilhados

Ficam em `internal/` na raiz, usados por mais de um serviço:

- `internal/store`: consultas PostgreSQL.
- `internal/migrations`: SQL embutido, aplicado por `store.Migrate` no primeiro serviço que subir.
- `internal/domain`: modelo relacional.
- `internal/secure`: credenciais mTLS.
- `internal/secret`: hash e verificação argon2id, a única implementação de hash do projeto.

## Loop de jogo de dono único

Esta é a regra mais importante do projeto.

Todo o estado do mundo pertence a **uma única goroutine** (`world.World.Run`). Nenhum outro lugar
altera esse estado e **não existe lock** nele. Isso reproduz o reactor single-thread do servidor
original, mantém a paridade de gameplay e evita duplicação de itens. A rede roda em uma goroutine por
conexão, que só troca mensagens com o loop por channels.

Consequências para código novo no caminho do jogo:

- **Handlers rodam dentro do loop** (`tmserver/internal/handler/`) e podem alterar o mundo diretamente.
- **Chamadas bloqueantes não podem travar o loop.** Chamadas ao dbServer ou ao billing rodam fora dele
  via `World.Go`, e o resultado volta para o loop.
- `pMob[]` é um **espaço de índices compartilhado**: `[0, MaxUser=1000)` são jogadores e
  `[MaxUser, MaxMob)` são mobs e NPCs. A numeração no protocolo depende disso.

## Fluxo de uma requisição

1. `world.Server` aceita a conexão CPSock.
2. `protocol` decodifica o frame.
3. `Dispatcher.Handle` roteia pelo `Type` da mensagem. Todas as rotas ficam em
   `tmserver/internal/handler/dispatch.go`.
4. O estado da sessão segue a máquina `CUser.Mode` (`UserEmpty` → `UserLogin` → `UserSelChar` →
   `UserPlay`), definida em `world/world.go`.

Os **comandos de chat** (`/armia`, `/buffs`, `/sair`, …) chegam como um *sussurro* cujo alvo é o nome
do comando, uma peculiaridade do `_MSG_MessageWhisper` legado. Por isso `handler/chat.go` os intercepta
no handler de sussurro. A lista com status de cada um está em `docs/game.md`.

## Protocolo e paridade

- **Não há criptografia real.** O CPSock usa ofuscação por tabela fixa (`pKeyWord`) e um checksum que
  não rejeita pacotes. `-reject-checksum` fica **desligado por padrão**.
- **O layout binário é por offset explícito.** Structs de rede usam `pack(1)` e structs de save usam
  alinhamento natural (MSVC x86). Leia e escreva por offset, nunca pelo alinhamento de struct do Go.
  Tamanhos-chave: `STRUCT_MOB` = 816 e `STRUCT_ACCOUNTFILE` = 7952.
- **A paridade exata de RNG é um objetivo.** O `rand()` do MSVC está reimplementado em
  `tmserver/internal/rng`. Preserve a ordem das chamadas no código de gameplay.
- Senhas e PINs legados eram texto puro. A reescrita usa **argon2id** e nunca persiste texto puro.

## Árvore de conteúdo

Com `-content` definido, o tmServer carrega e valida `Release/` no boot: taxas, catálogos, mapas,
templates BaseMob e `serv00.htm`. Taxas e catálogos são obrigatórios. Os mapas grandes são opcionais e
só geram aviso se faltarem. O docker compose monta `./Release` como somente leitura.

## Progresso do port

`make port-status` (ou `go run ./tools/portstat`) estima quanto do C++ de `Source/Code` já tem
equivalente em Go. O cálculo:

1. Divide cada arquivo C++ em unidades: funções, structs, classes e enums. Funções com mais de 100
   linhas viram blocos de 100 linhas (`-chunk`).
2. Lê todas as citações `Arquivo.cpp:N` ou `Arquivo.h:N-M` nos comentários Go.
3. Conta como portada a unidade que tem ao menos uma citação dentro dela. O percentual é ponderado por
   linhas.
4. Também conta funções legadas em estilo C (nome com `_`, como `Exec_MSG_Trade`) quando o nome aparece
   no código Go (`_MSG_Trade`). Em funções divididas em blocos, só o primeiro bloco conta. Desligue com
   `-names=false`.

Flags: `-files` mostra o percentual por arquivo, `-missing` lista o que falta, `-all` inclui as
ferramentas e o client patch, e `-json` gera saída para CI ou badge.

É uma estimativa. Código portado sem citação não é contado. **Cite sempre a origem legada nos
comentários**, por exemplo `// Server.cpp:3640-3647`, para manter o número fiel.

## Convenções

O guia oficial de estilo é `development-guidelines/Go-development-guidelines.md`. Pontos principais:

- `cmd/<bin>/main.go` só faz a montagem. A lógica fica em `internal/`. Não crie pacotes genéricos como
  `util` ou `common`.
- Nomes Go idiomáticos: `MixedCaps`, sem repetir o nome do pacote, getters sem `Get` e arquivos em
  `snake_case.go`.
- O erro é o último retorno, embrulhado com `%w` e contexto. Nunca ignore um erro sem um comentário
  justificando. `context.Context` é o primeiro parâmetro.
- Comente o **porquê**, principalmente as peculiaridades de paridade, e não o quê. Todo identificador
  exportado tem GoDoc.
- Testes são table-driven, no mesmo pacote e rodam com `-race`.
- Antes de commitar, todos estes precisam passar limpos: `gofmt`, `go vet`, `golangci-lint run`,
  `go build ./...`, `go test -race ./...` e `govulncheck ./...`.
- Segredos, como o DSN do banco, vêm de variáveis de ambiente e nunca ficam no código.

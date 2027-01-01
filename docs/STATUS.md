# Status do NeworldWYD

Situação em **27/12/2026**. Mantido por **LoKs00Dev**.

Para ver o número atualizado a qualquer momento, rode `make port-status`.

## Progresso do port (C++ → Go)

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

DBSrv e BISrv ficam baixos por desenho: o banco em arquivos foi trocado por PostgreSQL e o billing
por um gate gRPC simples. Atualize esta tabela com `make port-status-docs`.

O número é uma estimativa que tende a ficar abaixo do real: código portado sem citação da origem
não é contado. Veja "Progresso do port" em [ARQUITETURA.md](ARQUITETURA.md).

## O que já funciona

### Infraestrutura
- Quatro serviços em Go (tmServer, dbServer, binServer, webServer) com gRPC interno e mTLS opcional.
- Protocolo CPSock compatível com o cliente 7662 sem modificação: ofuscação, checksum e framing.
- Persistência em PostgreSQL, com 48 migrations aplicadas automaticamente.
- Importador das contas legadas (`dbserver convert`), com as senhas convertidas para argon2id.
- Loop de jogo de dono único, sem locks, contra duplicação de itens.
- RNG idêntico ao `rand()` do MSVC, para paridade de drops, refinos e críticos.
- Stack local com `make run-local` e build Docker por serviço.

### Conta e personagem
- Login de conta, senha numérica (`AccountSecure`) e bloqueio por erros de senha.
- Criação, seleção, login, logout e relogin de personagem.
- Classes, distribuição de pontos (`ApplyBonus`), score derivado e regeneração de HP e MP.
- Salvamento ao morrer e na saída do servidor.
- Limite de conexões sem login, log rotacionado e backup do banco a cada 6 h.
- Conta nova recebe Baús de Experiência e Esfera da Sorte (M); personagem novo começa com 1.000 de gold.

### Mundo
- Movimento, visão em grade, teleportes, portões e áreas.
- Spawn e respawn de mobs pelo `NPCGener`, IA de mobs e invocações.
- Clima, água, tempo e notícias do servidor.
- Montarias, ração e itens de montaria.
- Esferas da Sorte (N, M, A): os Perzen trocam por montaria de 30 dias, com a validade gravada no item.

### Combate
- Ataque físico e mágico, skills, crítico, buffs e debuffs (affects) com duração.
- PK mode, morte, perda de EXP, perdão e kill em PvP.
- Duelo.
- Cálculo de EXP com bônus, tabela de níveis e EXP do Nightmare.

### Itens e economia
- Inventário, carga, baú (cargo), depósito e saque de gold, e split de itens.
- Pegar, dropar e excluir itens, e loot dos mobs.
- Lojas de NPC (compra e venda), loja pessoal (autotrade) e troca entre jogadores.
- Uso de itens: poções, elixires, pílulas, gemas, cartas, cupons, escrituras, selos e pedras.
- Refino comum e especial, com mensagens de resultado.
- Cristais de extração e baú com overflow (grade 9x14 do legado).
- Composições: Odin, Lindy, Ehre, catálogo de combinações e variantes.
- Itens temporários, itens por nível e itens de doação (entrega pela fila do portal).

### Social
- Chat normal, sussurro, guild, party e avisos.
- Party, guild (estado, chat, info, expulsão e aliança) e guerra de guild.
- Reinos (Hekalotia e Akelonia), capas, Rei e guerra de reinos.
- Imposto das cidades e coletor de impostos com a guild dona da zona.
- Medalhas, fama (salva no banco), sub-nomes e zonas de guild.
- Contratos do reino (itens de contrato de Hekalotia e Akelonia), coroa e dragões do reino.
- Portões de troca (`trade_gate`) e regras de troca por guild.

### Quests e eventos
- Quests do legado (`_MSG_Quest`), quest diária e quests de novato.
- Pista de Runas: inscrição, kills, chefes, prêmios e portais.
- Campo de Treino, com multiplicador de EXP, trava de nível, buffs do Ajudante (120 s) e armas iniciais
  de graça no Unicórnio Puro.
- Lan House (N, M e A), com as Entradas na Aki.
- Natal: neve fixa para todos (`+set natal`).
- Kefra: evento, Hall e persistência.
- Coliseu diário de Azran.
- Vinhas (somem após o tempo e morrem com ataques) e drops dos Nyerds.
- Guerra de Castelos de Noatum (domingos 21:00), com altar e troca de dono.
- Nightmare, Guerra de Torres, Castelo, Dragão Dourado, Guarda Real, Olho Crescente e Molar de Gárgula.
- Sorteio horário (loteria).
- Evoluções: Arch, Celestial, Sub Celestial, Circle e Soul do Mortal.

### Comandos
- Teleportes por comando custam 100.000 de gold por uso.
- `/summon` (Foema puxa membro da party) e `/online`.
- Comandos de jogador: `/armia`, `/erion`, `/azran`, `/gelo`, `/noatun`, `/kefra`, `/torre`, `/arch`,
  `/rei`, `/reino`, `/selados`, `/amagos`, `/agua`, `/buffs`, `/sair`, `/destravar40`, `/destravar90` e `/arcana`. A lista completa está
  em [game.md](game.md).
- Comandos de GM: `kick`, `notice`, `goto`, `summon`, `spawn`, `item`, `setlevel`, `setgold`, `ban`,
  `unban`, `guildname`, `guildfame`, `sorteio` e `noatum`, eventos de drop global (`+set ev*`), tabela do Dragão Dourado (`+trsource`, `+trtarget`, `+trrate`) e os demais comandos legados.

### Web-api (webServer)
- Cadastro e login web, e lista dos meus personagens.
- Rankings de EXP e de duelo.
- Recompensa diária.
- Loja de doação, recarga, perfil do pagador e faturamento.
- Painéis de admin para NPCs, templates de mobs, drops, AttributeMap, catálogo de itens, ícones de itens
  e eventos do mundo.

## O que falta

- `/crias`: não há coordenada na fonte legada.

Regras do DBSrv legado, revisadas em 26/12/2026. Portadas depois da revisão:

- Senha numérica exigida para criar, apagar, entrar com personagem e trocar o PIN.
- Fama das guilds zerada no domingo às 00:00 (`Server.cpp:2061-2083`).
- Bloqueio de conta com prazo: `/gm ban <nome> <dias>`.
- Qualquer nível pode ser apagado (a trava do legado está comentada, `CFileDB.cpp:1340-1354`).

Ficaram fora por não se aplicarem: transferência entre servidores, billing antigo, janelas e logs do
Windows, a ferramenta de administração remota e o ranking de EXP em arquivo.

Para a lista completa de funções sem equivalente citado em Go, rode `make port-status ARGS="-missing"`.

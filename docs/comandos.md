# Comandos do servidor

Lista dos comandos que o `tmserver` aceita, com a função de cada um. Atualizada em 15/12/2026 (rodada 39). Onde há referência `arquivo.cpp:linha`, o comando vem do legado; "novo" marca o que não existe no legado.

## Como usar

- Comandos de GM são digitados no chat como `/gm <comando>`. O cliente os manda como sussurro para o alvo `gm`.
- Só passa quem tem conta com papel de moderador ou superior (`account.role`). Quem não tem é ignorado em silêncio e a tentativa vai para o log. O legado usava `Level >= 1000`; aqui não vale.
- Todo comando de GM é registrado no log (`gm command`) antes de executar.
- Os comandos com `+` seguem a sintaxe do legado (`/gm +set level 400`). Eles estão em `handler/gm_legacy.go`. Os sem `+` (`/gm kick`, `/gm item`...) são os modernos, em `handler/gm.go`.
- Valor que não é número lê como 0, como o `sscanf` do legado.
- Nome de personagem com espaço usa `_` no lugar do espaço (`+kill`, `+gift`).
- "Vale até reiniciar" quer dizer que a mudança fica só na memória do `tmserver`.

## Comandos modernos (`/gm <comando>`)

| Comando | Função |
|---|---|
| `kick <nome>` | Desconecta um jogador online. Um moderador não derruba outro de nível igual ou maior (`imple.cpp:1824`). |
| `notice <texto>` (ou `aviso`) | Aviso para todos os jogadores em jogo. |
| `goto <nome>` (ou `ir`) | Leva você até o jogador online. |
| `summon <nome>` (ou `puxar`) | Puxa o jogador online até você. |
| `spawn <id>` | Cria uma criatura de teste na sua posição, pelo índice do roster de invocações. |
| `item <índice> [qtd]` | Dá o item ao seu inventário; `qtd` grava o empilhamento (limitado ao máximo da pilha). |
| `setlevel <n>` | Sobe você até o nível n. Só sobe; nível igual ou menor não faz nada. |
| `setgold <n>` | Define o ouro que você carrega. |
| `ban <nome ou conta>` / `unban <nome ou conta>` | Bloqueia ou libera uma conta. Se o jogador está online, a conta dele é bloqueada e ele é derrubado. O login recusa conta bloqueada. |
| `guildname <id> <nome>` | Dá nome de exibição a uma guild. |
| `guildfame <id> <fama>` | Define a fama da guild. |
| `weather <0\|1\|2\|auto>` (ou `clima`) | Força o clima (0 limpo, 1 e 2 os outros climas); `auto` volta ao sorteio automático. |
| `sorteio on\|off` / `sorteio premios <itens...>` / `sorteio premios padrao` | Liga e desliga o sorteio e troca a lista de prêmios. |
| `noatum [anunciar\|abrir\|fechar\|fim]` | Avança a guerra de Noatum para o passo escolhido; sem argumento mostra o estado. |

## Comandos do legado (`/gm +...`)

### Avisos, jogadores e mobs

| Comando | Função |
|---|---|
| `+notice <texto>` | Aviso para todos. |
| `+kick <nome>` | Desconecta o personagem. |
| `+mute <nome>` | Liga ou desliga o chat do jogador (`imple.cpp:1517`). |
| `+muteall` / `+desmuteall` | Cala ou libera o chat de todos (`imple.cpp:1537`). |
| `+chiefnotice <texto>` | Painel para os líderes de guild. |
| `+chiefsummon` | Leva os líderes de guild dona de cidade para a zona dela (`SendFunc.cpp:195`). |
| `+gsummon <guild>` | Puxa os jogadores da guild até você. |
| `+allsummon` | Puxa todos os jogadores até você. |
| `+teleport <x> <y>` | Teleporta você; valor menor que 100 conta como bloco de mapa de 128 células (`imple.cpp:1795`). |
| `+kill <nome do mob>` | Mata todos os mobs com esse nome, creditado a você. |
| `+generate <índice>` | Gera o bloco do `NPCGener.txt` na sua posição. |
| `+create <arquivo>` | Cria o mob do diretório de bosses na sua posição; não renasce (`imple.cpp:675`). |
| `+rebuild` | Reconta os geradores (`RebuildGenerator`, `Server.cpp:3814`). |
| `+saveall` | Salva todos os personagens (`imple.cpp:34`). |
| `+snoop` | Liga ou desliga o modo invisível do GM (`imple.cpp:1567`). |
| `+gift <nome> <item> [ef1 v1 ef2 v2 ef3 v3]` | Dá o item ao inventário do jogador, ou à loja do NPC. |
| `+buff <tipo>` | Aplica o efeito de afecção no seu slot 0 por 162000 ticks. |
| `+nobuff` | Limpa seus buffs. |
| `+emotion <a> <b>` | Toca um emote/animação em você. |
| `+learn` | Libera todas as skills. |
| `+class <n>` | Troca sua classe. |
| `+cp <n>` | Define seus pontos de PK (1 até o máximo). |
| `+frag <n>` | Define seu total de mortes (frags). |
| `+soul <0..255>` | Define a alma do seu personagem. |
| `+fame <guild> <valor>` | Soma fama à guild. |
| `+guildfame set <guild> <fama>` | Define a fama da guild. |
| `+weather <0\|1\|2\|auto>` | Igual a `/gm weather`. |

### Eventos, guerra e configuração

| Comando | Função |
|---|---|
| `+weekmode <0..5>` | Força o modo da guerra de guilds; outro valor desfaz (`imple.cpp:827`). |
| `+guildday <0..6>` | Dia da guerra (0 domingo). |
| `+guildhour <0..23>` | Hora da guerra; também move o Coliseu. |
| `+newbiehour <0..23>` | Hora do Coliseu de iniciantes (`imple.cpp:819`). |
| `+gtorrehour <0..23>` | Hora da guerra de torre da semana. |
| `+battleroyal <item>` | Prêmio da Batalha Real; 0 desliga o evento (`imple.cpp:930`). |
| `+statsapphire <0..64>` | Preço do Mestre Haby. |
| `+dropitem 0\|1` | Liga ou desliga soltar item. |
| `+maxnightmare <n>` | Entradas contadas por mapa e ciclo do Pesadelo. |
| `+partydif <n>` | Diferença de nível aceita no grupo. |
| `+impost` | Zera o cofre de imposto de todas as cidades (`imple.cpp:1169`). |
| `+killkefra` | Mata todos os mobs do Kefra, creditado a você (`imple.cpp:1660`). |
| `+createkefra` | O ciclo do Kefra volta a estar vivo. |
| `+waterexp <sala 0=N 1=M 2=A> <exp>` | Muda a EXP das salas da Água (`imple.cpp:1206`); só em memória. |
| `+nigexp <sala 0=N 1=M 2=A> <exp>` | Muda a EXP das salas do Pesadelo (`imple.cpp:1390`); só em memória. |
| `+trsource`, `+trtarget`, `+trrate` | Tabela de troca do Dragão Dourado: item de origem, itens de destino e taxas. Vale até reiniciar. |

### `+set <campo> <valor>` no seu personagem

| Campo | Função |
|---|---|
| `level <n>` | Muda o nível (1 a 2010); subindo, usa o caminho normal de level up. |
| `exp <n>` | Define a EXP. |
| `hp <n>`, `mp <n>` | HP e MP máximos e atuais. |
| `ac <n>`, `dam <n>` | Defesa e ataque base. |
| `str`, `int`, `dex`, `con <n>` | Atributos base. |
| `special0..special3 <n>` | Valor base de cada uma das quatro skills (BaseSpecial). |
| `special <n>` | Pontos de skill para distribuir (SpecialBonus). |
| `critical <n>` | Crítico base. |
| `coin <n>` | Ouro. |
| `skillbonus <n>`, `scorebonus <n>` | Pontos de skill e de atributo para distribuir (SkillBonus, ScoreBonus). |
| `classmaster <n>` | Mortal, Arch, Celestial... |
| `clearskill` | Reseta as skills. |
| `sanc <n>` | Refino das peças 0 a 7 (+10 = 250 ... +15 = 255). |
| `clearcarry` | Esvazia o inventário. |
| `item <índice> [ef1 v1 ef2 v2 ef3 v3]` | Cria o item no primeiro slot livre. |

### `+set` de servidor

| Campo | Função |
|---|---|
| `rate <1..10000>` | Taxa global de EXP em % (100 = normal). Novo; vale até reiniciar. |
| `droprate <1..10000>` | Taxa global de drop de item dos mobs (100 = normal; 200 = dobro). Não altera ouro e poção. Novo; vale até reiniciar. Com o Kefra vivo a taxa cai pela metade. |
| `double <n>` | Diferente de 0 dobra a EXP de PvE (`imple.cpp:1024`). |
| `potiondelay <ms>` | Intervalo entre poções (`imple.cpp:628`). |
| `reloadfile` | Relê `SancRate.txt`, `CompRate.txt` e `QuestsRate.txt` sem reiniciar (`imple.cpp:251`). Se a leitura falhar, nada muda. |
| `champ <zona> <guild>` | A guild vira dona da cidade (`imple.cpp:1052`). |
| `chall <zona> <guild>` | A guild desafia a cidade (`imple.cpp:1052`). |
| `dungeonevent <0\|1>` | Liga ou desliga o evento do calabouço (`imple.cpp:1041`). Só age com blocos de `MinuteGenerate` 3800 ou mais. |
| `gate <item> <x> <y> <rotação>` | Cria um portão. |
| `destroygate <id>` | Remove o portão. |
| `cgate <id>` | Tranca o portão. |
| `ngate <id>` | Fecha o portão (só se estiver aberto). |
| `ogate <id>` | Abre o portão. |
| `closearmia`, `openarmia` | Tranca ou abre o portão de Armia (item 4143). |
| `mgate <x> <y>` | Fecha o objeto 45 e o move para a posição. |

Um portão só muda de estado entre aberto e fechado/trancado, como o `UpdateItem` do legado.

### Drop de evento (um evento por vez)

Dá um item aos mobs mortos, com chance, em todo o servidor ou numa cidade. Legado: `imple.cpp:940-1020`, exceto `evzone` e `evpct`, que são novos.

| Campo | Função |
|---|---|
| `evitem <id>` | Item que cai. |
| `evstart <n>`, `evend <n>` | Faixa de números de série; `evstart` também define o próximo número. |
| `evrate <N>` | Chance de 1 em N por morte (`evrate 100` = 1%). Desfaz o `evpct`. |
| `evpct <0.01..100>` | Chance em % por morte (`evpct 2.5`). Novo. |
| `evzone <0..5>` | 0 = servidor inteiro; 1 Armia, 2 Azran, 3 Erion, 4 Nippleheim, 5 Noatum: o mob precisa morrer dentro da cidade. Novo. |
| `evindex 0\|1` | Grava o número de série no item. |
| `evnotice 0\|1` | Aviso para todos quando o item cai. |
| `evon 0\|1` | Liga ou desliga. Só liga com item, faixa e taxa definidos. |
| `evdelete 0\|1` | Os logins passam a apagar o item do evento. |

Vale até reiniciar ou até a próxima mudança de configuração pelo painel web.

## Comandos de jogador

Digitados no chat como `/comando`. O cliente os manda como sussurro para o alvo com o nome do comando (`_MSG_MessageWhisper.cpp`).

| Comando | Função |
|---|---|
| `/armia`, `/azran`, `/erion`, `/gelo`, `/torre`, `/arch`, `/selados`, `/amagos`, `/agua`, `/noatun` | Teleporte para a cidade ou área (com custo; recusado em guerra). |
| `/kefra` | Vai até o Kefra: com ele vivo para na porta do chefe; derrotado, abre o continente desconhecido. |
| `/rei`, `/king` | Teleporte do rei. |
| `/reino`, `/kingdom` | Teleporte do reino (depende da capa). |
| `/getout` | Abandona a cidadania da cidade. |
| `/qst` | Estágio da quest dos cristais do Arch. |
| `/time` | Hora do servidor. |
| `/nt`, `/nig`, `/day` | Respostas internas pedidas pelo cliente (entradas no Pesadelo, hora, dia). |
| `/online` | Quantos jogadores online. |
| `/donate` | Saldo de doação da conta. |
| `/snd <texto>` | Guarda a mensagem de ausência que aparece para quem consulta você. |
| `/tab <texto>` | Define o texto da aba do seu personagem (até 25 caracteres). |
| `/summon <nome>` | Foema com a skill de invocação puxa um membro do grupo até si. |
| `/relo <nome>` | Teleporta você até um membro do grupo. |
| `/buffs` | Limpa a barra de buffs. |
| `/cp` | Mostra seus pontos de caos. |
| `/gritar`, `/spk` | Usa a Trombeta Mágica. |
| `/destravar40`, `/destravar90` | Libera os travamentos de nível do Celestial. |
| `/arcana` | Entrega a quest Cythera Arcana (só Celestial): define o círculo e dá o item 3507 no Equip[1]. |
| `/criar` (ou `/create`) | Cria guild. |
| `/subcreate` | Cria subguild. |
| `/index` | Mostra o índice da guild. |
| `/handover` | Passa a liderança da guild. |
| `/summonguild` | Puxa os membros da guild. |
| `/expulsar` | Expulsa membro da guild. |
| `/sair` (ou `/abandonar`) | Sai da guild. |
| `/guild` | Lista das guilds. |
| `/guildtax <n>` | Define o imposto da cidade (líder da guild dona). |
| `/guildon`, `/guildoff` | Liga ou desliga o chat da guild. |
| `/fimguerra`, `/fimirma` | Encerra a guerra ou a aliança de guild. |
| `/contaprincipal` | Responde que a conta é a primária. |
| `/not <texto>` | Aviso (passa pelo `/gm notice`, só para GM). |
| `/r` | Responde a quem sussurrou por último. |

## Comandos do legado que o Go não tem

Estão em `Source/Comandos GM.txt` e não foram portados: `+blessmoney`, `+itemdestroy`, `+setcastledoor`, `+pkgate`, `+setchangeRuneZone`, `+quizmode`, `+quizdoor`, `+quizresultx`, `+quizresulto`, `+randomquiz`, `+setrandomquiz`, `+readrandomquiz`, `+sendrandomquiz`, `+set reboot`, `+set partybonus`, `+reloadnpc`, `+reloadguild`, `+set decay`, `+set billmode`, `+set billfree`, `+set potioncount`, `+set guildboard`, `+log`, `+readguildname`, `+set deadpoint`, `+set drop` (no legado também não funciona), `+event`, `+set buildhtml`, `+set clearquest`, `+set merchant`, `+set attackrun`, `+save`, `+read`. O quiz e o Big Cubo não existem no Go (`SetBigCuboDoor` não tem chamador no legado).

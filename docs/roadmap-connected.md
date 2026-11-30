# AzerMind · inventário funcional e validação Connected

Auditoria de 27/11/2026 na árvore de trabalho de `main`, a partir de `1ef1beb`. O cliente instalado informa Forever 1.60.1.71139. A inspeção das APIs instaladas foi somente leitura. Os testes de interface executam os scripts do addon num simulador Lua.

## AZ-003 · inventário de regressão

| Fluxo do jogador | Implementação | Evidência e lacuna |
|---|---|---|
| Abrir o chat, digitar, manter foco, enviar, cancelar ou reconectar | `Bindings.xml`, `AzerMind.lua`, `Codec.lua` | `addon_test.js`, `multipart_test.js` e `grimoire_interaction_test.js` exercitam envio, atalhos, cancelamento e composição. Foco físico, latência e captura requerem WoW. |
| Históricos, horário, copiar, reenviar, excluir e desfazer | `AzerMind.lua`, `Links.lua`, `Connected.lua` | Testes de bolhas em `addon_test.js` e `grimoire_refinement_test.js`. Pesquisa por mensagem, ação contextual e cópia cobertas em `connected_test.js`. |
| Agente, modelo, reasoning, guias, som e aparência | `Settings.lua`, `AzerMind.lua`, `Theme.lua` e adaptadores de provedores | `codex_settings_test.js`, `agents_test.js`, `grimoire_settings_test.js`, `restedxp_context_test.js`. Reprodução audível, combinação com a escala da UI e modelos disponíveis na conta exigem ambiente real. |
| Contexto autorizado, inventário, bolsas, banco, filtro de nível e seleção por página | `AzerMind.lua`, `Items.lua`, `Catalog.lua`, `Auction.lua` | `addon_test.js`, `grimoire_items_test.js`, `auction_test.js` e `connected_test.js`. O banco usa a última informação acessível ao personagem. |
| Missões por cidade/zona, log ativo, entregáveis, páginas, elegibilidade e marcações | `Quests.lua`, `Catalog.lua`, `Map.lua`, `RouteQuestContext.lua` | `grimoire_quests_test.js`, `route_quest_context_test.js` e `map_addon_test.js`. Elegibilidade e coordenadas podem ser desconhecidas na base. |
| Referências de item, magia, missão, NPC e instância, tooltip e ação por clique | `Links.lua`, `Instances.lua`, `Catalog.lua` | `addon_test.js`, `grimoire_instances_test.js`, `grimoire_reference_test.js` e `connected_test.js`. O cliente fornece os tooltips nativos. |
| Coexistência com outros addons | `GearQuestContext.lua`, `JournalContext.lua`, `RestedXPContext.lua`, `Connected.lua` | Testes isolam ausência, dados parciais e chamadas com falha. A combinação de addons instalada requer validação no jogo. |
| Instalação e migração da configuração e dos dados | `setup.js`, `tools/install-grimoire.js`, `tools/verify-installed.js` | `setup_test.js` e `grimoire_install_test.js` passaram em árvores temporárias, com conferência dos bytes do addon, preservação do inbox e restauração. |

## APIs utilizadas

| Addon | Revisão consultada | Comportamento do AzerMind |
|---|---|---|
| Questie | Forever 12.15.0, `Public/GetQuestObjectiveIconForUnit.lua` | Consulta `Questie.API.GetQuestObjectiveIconForUnit(guid)` após `isReady`, para um NPC sob o cursor e com missões autorizadas. A pergunta continua disponível sem o marcador. |
| TomTom | v4.4.1-release, `core/waypoints.lua` | A ação de marcar uma missão chama `:AddWaypoint(map, x, y, options)` com coordenadas normalizadas e um waypoint temporário. Remove somente o identificador associado ao AzerMind. Os marcadores nativos continuam funcionando sem TomTom. |
| Auctionator | 354, `Source/API/v1/GetAuctionPrice.lua` e `GetAuctionAge.lua` | Como alternativa ao AHledger, consulta `GetAuctionPriceByItemID` e `GetAuctionAgeByItemID`, com o identificador de chamada AzerMind. O preço vem da última varredura e a idade é em dias. Valores ausentes não são inferidos. |
| Syndicator | 293, `API/Main.lua`, `Tracking/ItemSummaries.lua` | Consulta `GetInventoryInfoByItemID(id, true, true)` e compara nome/reino com `GetCurrentCharacter()`. Mostra bolsas/banco do personagem atual somente no tooltip local. A API de resumo não fornece horário da coleta. |
| AtlasLootClassic | Código upstream de `Data/Droprate.lua`, blob Git `04eaaac561635b47cec38226a520576501921a1f`. [API](https://github.com/Hoizame/AtlasLootClassic/blob/master/AtlasLootClassic/Data/Droprate.lua) | Consulta `AtlasLoot.Data.Droprate:GetData(npcID, itemID)` para um NPC já registrado como fonte de um item. O tooltip identifica a tabela estática e a idade desconhecida. Esse addon não estava instalado no cliente inspecionado. |

## AZ-031 a AZ-036 · implementado, pendente de validação no jogo

| ID | Entrada funcional | Aceite local |
|---|---|---|
| AZ-031 | Marcar/remover destino pelo menu da missão e usar o atalho do cursor sobre um NPC | Fonte instalada conferida, mark/remove real no VM, Questie opcional e isolamento de propriedade do waypoint. |
| AZ-032 | Hover de item no seletor e de NPC nas fontes de um item | Preço histórico e idade, inventário local e taxa da tabela identificados por origem. Ausência de um addon preserva o restante do tooltip. |
| AZ-033 | Key Bindings → AzerMind → Ask AzerMind about the cursor, ou `/azermind cursor` | Cria rascunho editável com tipo, nome e ID. A prévia e o envio consultam a autorização, incluindo após reconexão. O cursor ignora personagens de jogadores. |
| AZ-034 | Status do chat enquanto o provedor ou a ferramenta publica progresso | Node/Go reconhecem início, fim e falha de MCP; o registry Go usa o mesmo vocabulário. A UI mostra a operação conhecida mais recente e o cancelamento encerra a espera local. Provedores que não reportam eventos continuam com status genérico. |
| AZ-035 | Mensagem recebida com um token isolado como `[[item:2589:Linen Cloth]]` | Referência isolada mostra tipo e link na mesma linha. Em texto corrido, o link conserva sua posição. ID inválido e tipo desconhecido preservam o rótulo legível. Renderizar não executa nenhuma ação de jogo. |
| AZ-036 | `/azermind history`, menu da conversa e ação **Find in this chat** no menu de uma entidade | Pesquisa local, inclusive no corpo da mensagem além do trecho exibido. Abre cópia selecionável. A ação da entidade preenche a busca com o seu nome. |

Comandos focados: `node --test tests/connected_test.js` (5 passaram); `node tests/order_check.js` (Lua 5.1 e ordem); `node --test tests/grimoire_install_test.js tests/setup_test.js` (9 passaram). Dentro de `client-go`, passaram `go test ./internal/agents -run TestMCPActivity` e `go test ./internal/bridge -run TestCursorObservations`. As suítes de itens, rotas e integração validam o alcance complementar descrito no inventário.

## Roteiro no Forever

1. Carregar o addon instalado e recarregar a interface. Vincular **Ask AzerMind about the cursor** nas teclas do jogo. Com compartilhamento desligado, passar sobre um item na bolsa e acionar a tecla. Conferir a orientação de permissão e o rascunho intacto. Habilitar o inventário, repetir, conferir o ID no rascunho e desligar a permissão antes de enviar. Repetir com magia e missão, usando suas respectivas categorias.
2. Com Questie pronto, passar sobre um NPC com marcador de objetivo e repetir o atalho. Comparar o rascunho com o marcador do Questie. Repetir com um jogador e verificar que nenhum nome de jogador entra na pergunta.
3. Marcar uma missão pelos controles de AzerMind, conferir zona e coordenadas no mapa e na seta do TomTom e remover o marcador. Conferir que um waypoint pessoal em outra posição continua presente. Repetir com TomTom desligado.
4. Com AHledger desabilitado, passar sobre um item que já apareceu na varredura do Auctionator e comparar o preço com o tooltip do addon. Conferir a idade, inclusive em item sem cotação. Com Syndicator, comparar bolsas/banco do personagem atual. Em instalação compatível com AtlasLootClassic, conferir a taxa em um par NPC/item conhecido. Reabrir os mesmos painéis com os addons opcionais desabilitados.
5. Enviar uma pergunta que consulte as missões via ferramenta; observar status e cancelar outra consulta em andamento. Abrir uma conversa antiga, procurar termo do meio de uma mensagem, abrir o resultado e copiar. Pedir uma referência de item verificado em linha isolada, passar sobre o link e abrir **Find in this chat** pelo clique direito. Repetir em UI mínima e em escala habitual para verificar alcance dos menus.

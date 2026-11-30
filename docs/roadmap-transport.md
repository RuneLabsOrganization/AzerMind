# ADR-003 — Protocolo e adaptação do transporte existente

Adotado para desenvolvimento local em 2026-11-27. AZ-012 permanece em revisão até o ensaio com WoW Forever. A decisão preserva o transporte da árvore principal e o fallback de reload.

## Contrato 2.0

| Mensagem lógica | Formato e comportamento |
|---|---|
| Request | Campos separados pelo byte 31 na ordem token da instalação, chat, ID decimal, pasta, flags, título, contexto opcional e texto. A flag `c` identifica contexto. Registros curtos podem compartilhar um frame, separados pelo byte 30. O Lua remove esses delimitadores dos valores. |
| Capabilities | Ao conectar, o Lua envia hello com flag `h`. Inbox e slots anunciam a versão e as extensões disponíveis. `protocol={version=2,fragmentChecksum="adler32"}` habilita F2. Peers anteriores e capacidades ausentes usam F1. A versão de contexto é independente. |
| Response e error | Tabela de replies em arquivo Lua com texto escapado, ID, chat, agente, status `done` ou `error` e resumo opcional. A sessão de uma resposta normal identifica a conversa do provedor. O chat e o ID pendente identificam o pedido no jogo. |
| Event | `working` contém o progresso disponível. Sinais e heartbeats são opcionais. O hello oferece presença e metadados. A granularidade do progresso depende do provedor. |
| Cancel e recibos | `cancel=<id>` identifica o pedido original na mesma sessão e chat. Repetir o controle mantém o alvo cancelado. A resposta `cancel-ack` traz o ID do controle e o token do addon. O polling de slots e o reload continuam disponíveis quando o canal de sinal falha. |

O ID completo está no registro. O cabeçalho de pixel usa os 16 bits baixos. O chat aceita 48.000 bytes de texto, o orçamento básico de contexto é de 14.000 bytes, e os receptores aceitam até 65.000 bytes montados. A geometria de envio atual comporta 2.392 bytes por frame. O codec verifica Fletcher-16 em cada frame.

### Fragmentação e recuperação

O particionamento divide bytes antes da decodificação UTF-8. Um F1 contém seis campos, `F1, sessão, id, parte, total, hex`. F2 contém cinco, `F2, sessão, id, parte/total/adler32, hex`. Os separadores reais são bytes 31. O Adler-32 usa oito dígitos hexadecimais minúsculos e cobre o registro integral, inclusive metadados e contexto. Ele detecta corrupção acidental. Leitores anteriores ignoram o F2 de cinco campos mesmo durante uma troca de versão.

O Lua emite partes de 1.100 bytes. Os leitores aceitam de 2 a 80 partes de até 2.500 bytes, 32 montagens simultâneas e expiração de 120 segundos a partir da primeira parte. Reordenação e repetição são permitidas. Identidade ou integridade divergente, UTF-8 inválido e série incompleta impedem a entrega de uma pergunta parcial. Após timeout do strip o Lua tenta em F1, até três tentativas no total. O outbox persistido permite recuperar a última pergunta ao recarregar. A bridge consulta pedidos ativos, fila e IDs já tratados antes de iniciar um provedor.

`bridge/input-transport.js` e `client-go/internal/transport/input.go` entregam jobs ao escalonador a partir de frames do helper ou do outbox. `bridge/protocol.js` e `client-go/internal/protocol` fazem parsing e montagem. Os adaptadores de provedor recebem jobs independentemente da origem. Se o setup precedeu o primeiro login, o fallback pode descobrir uma única conta no cliente configurado. Com várias contas, usa o caminho escolhido na configuração.

### Alternativas e revisão

Um envelope integral em JSON exigiria mudar todos os pedidos e acrescentaria escape à faixa de pixels. A extensão aditiva preserva peers mistos e mantém pedidos curtos idênticos. A captura, os slots e os sinais existentes continuam sujeitos às limitações de FPS, latência, número de slots e políticas do cliente. Reavaliar a decisão após benchmark in-game e evidência de compatibilidade.

## Entrega de respostas e recuperação

O addon mantém um `pendingId` por chat. Na bridge Go, o término do provedor grava o respectivo ID tratado e a resposta pendente na mesma atualização atômica de `state.json`. O som `sig` sinaliza conclusão somente depois de Inbox e de todas as cópias de slot serem gravadas. O som `ack` de entrada confirma recebimento e os recibos de hello/cancel são controles separados. Uma falha temporária na gravação de um slot deixa a resposta pendente para o próximo polling, inclusive após reiniciar o cliente Go. A repetição não chama novamente o provedor nem insere outra mensagem no histórico.

Cada envio e retry de resposta usa a mesma exclusão mútua. A retirada de uma pendência exige coincidência da chave sessão/chat e do ID original. A resposta mais recente de um chat substitui a anterior quando o jogador já avançou para outro pedido. Uma falha na persistência do próprio estado deixa o resultado em memória e a bridge tenta salvá-lo antes de publicar. Se a máquina desligar enquanto nenhum disco aceita gravação, esse resultado em memória não é recuperável. Os clientes Go e Node desta versão leem a mesma pendência ao alternar a engine. O teste TestPendingTerminalHandoffWithNode bloqueia um slot, interrompe a primeira engine e entrega a resposta original com a segunda, nos dois sentidos, com o provedor ausente. A representação de ícones e o escopo de macros também são verificados.

Os testes `TestReplyWaitsForDedupPersistenceBeforePublishing`, `TestFailedSlotDeliveryRecoversAfterRestartWithoutRerunningTheProvider` e `TestOldReceiptCannotClearNewerPendingReply` reproduzem esses três limites usando diretórios temporários.

## Benchmark do parser local

### Extensões negociadas para o candidato de contexto incremental

O companion Go anuncia `protocol.contextSchema=2` e `protocol.stripProfile=2` nos slots e na Inbox. O campo antigo de contexto continua disponível para addons v1. Ao conectar a uma bridge sem as extensões, o novo addon usa o formato compatível. O protocolo de [contexto incremental](roadmap-context.md) distingue entrega, aplicação do contexto e fim do pedido.

O perfil compacto usa células físicas de 2 × 2 pixels na borda superior. Cada quadro fica visível por 400 ms. Entre fragmentos há um intervalo de 100 ms. Um ACK corresponde ao ID completo e à sessão do addon. O sinal sonoro indexado apenas antecipa a consulta ao slot. Depois da exibição de um quadro completo ou do último fragmento, o addon permite até duas consultas antecipadas ao recibo. Sem confirmação, o pacote continua na fila para repetição. O fallback de reload permanece disponível. O alvo de 0,5 s se refere à soma dos intervalos realmente visíveis de uma pergunta curta e depende de medição no jogo.

Windows 10.0.26300 x64, i9-13900KF, 63,8 GiB, Node 22.18.0. Cada cenário usa 25 aquecimentos e 500 pedidos sintéticos. O teste compara cada texto recebido. O relógio mede do frame já decodificado até o job. O teste de reload começa com o conteúdo de SavedVariables em memória. A execução ocorreu em paralelo com desenvolvimento local, sem estabelecer uma meta de desempenho.

| Parser e bytes de texto | Baseline 1ef1beb p50/p95 (µs) | Árvore 2.0 p50/p95 (µs) |
|---|---:|---:|
| Frame curto, 128 | 1,7 / 2,4 | 1,7 / 2,7 |
| Reload, 128 | 2,5 / 3,1 | 2,6 / 4,2 |
| F1, 4.362 | 18,3 / 45,4 | 20,1 / 55,5 |
| F2, 4.362 | — | 44,5 / 166,0 |
| Reload, 4.362 | 17,2 / 35,1 | 18,1 / 31,5 |
| F1, 48.000 | 154,2 / 303,5 | 179,9 / 358,2 |
| F2, 48.000 | — | 338,8 / 625,0 |
| Reload, 48.000 | 173,6 / 295,5 | 158,4 / 235,8 |

Falhas e duplicatas observadas: zero. RSS do Node: 33,4–42,4 MiB na baseline, 33,4–57,7 MiB na árvore atual. CPU idle do processo em um segundo: 0%. A soma de CPU dividida pelo tempo de parede variou de 0–158% de um núcleo na baseline e de 0–143% na árvore atual. Os cenários curtos ficam abaixo da resolução do contador de CPU do Windows. Os números excluem captura, renderização Lua, polling, disco, provedor e FPS.

Comando atual: `node tools/benchmark-transport.js`. Para reproduzir a coluna histórica, exporte `bridge/protocol.js` e `bridge/wowhead.js` de `1ef1beb` para a mesma pasta temporária, configure `AZERMIND_BENCH_PROTOCOL` com o caminho absoluto para o protocolo exportado e execute `node tools/benchmark-transport.js --legacy-only`.

## Verificação e ensaio no cliente

- `node --test tests/multipart_test.js` cobre a fixture compartilhada com UTF-8, checksum incorreto, reordenação, repetição, expiração, identidade e o caminho reload → provedor simulado → Inbox e slots. Reiniciar com o mesmo outbox executa o provedor apenas uma vez.
- `node --test --test-name-pattern="negotiates multipart" tests/addon_test.js` carrega o Lua real, recebe capacidades pelo slot de hello, envia pelo chat e verifica negociação e downgrade no primeiro retry.
- `node tests/codec_test.js` exercita o encoder Lua e o decoder Windows com imagens sintéticas, variação de brilho, cor, escala e falhas de checksum. Passaram os 16 casos.
- Em `client-go/`, `go test ./internal/protocol ./internal/transport` cobre a mesma fixture, fallback, slots, sinais, publicação atômica, descoberta de conta e integridade.
- **AZ-005 e AZ-012 pendentes no jogo.** Anotar build do cliente e engine. Usar um chat de teste e enviar ao menos 20 pedidos curtos e 20 multipart com texto conhecido. Registrar p50/p95 de Send→ACK e de resposta publicada→resposta visível separadamente do tempo do provedor. Medir FPS parado, durante rotação e após o ACK. Testar cancelamento, reconexão e reenvio no mesmo chat. Parar a bridge durante uma solicitação, reiniciá-la e verificar a recuperação do último outbox com reload. Conferir uma única resposta por ID. Repetir com Lua e bridge em versões mistas antes da liberação.

Ao iniciar o benchmark, pedidos novos recebem a flag opcional `bench`. O campo opcional `providerMs` mede o tempo de parede da chamada à CLI, incluindo inicialização e ferramentas, antes da publicação final. Go e Node usam relógios monotônicos. Solicitações locais e clientes anteriores podem omiti-lo. A diferença para Send → final inclui fila, comunicação, processamento da bridge e polling.

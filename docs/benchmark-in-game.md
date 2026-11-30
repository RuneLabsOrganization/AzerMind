# Medição no WoW Forever

O comando `/azermind bench` com os argumentos abaixo mede solicitações que o jogador envia pelo chat normal. A medição começa desligada. O relatório pode ser copiado e contém somente contagens, tempos, tamanhos, FPS e versão do cliente.

| Comando | Resultado |
|---|---|
| `/azermind bench start` | Começa uma coleta. Se outra coleta já estiver ativa, preserva os dados dela. |
| `/azermind bench status` | Abre o relatório atual ou o último relatório concluído em uma caixa de cópia. |
| `/azermind bench stop` | Encerra a amostragem e substitui os registros temporários pelo relatório agregado. |

## Ensaio para AZ-005 e AZ-012

1. Anotar o commit da bridge/addon, engine Node ou Go, provedor/modelo, máquina, escala da UI e addons habilitados. Abrir um chat de teste e conectar. Escolher uma pergunta curta e uma pergunta sintética com alguns milhares de bytes que acione multipart. Usar a mesma pergunta e modelo nas comparações.
2. No modo pixel, iniciar a coleta e deixar o jogo parado por pelo menos 30 segundos na mesma cena. Enviar manualmente pelo menos 20 perguntas curtas e aguardar a exibição de cada resposta. Parar e copiar o relatório. Iniciar outra coleta, repetir com 20 mensagens multipart e copiar esse relatório separadamente.
3. Em uma coleta dedicada, verificar o reenvio, o cancelamento e a desconexão/reconexão. Interromper a bridge de teste depois de um envio e reiniciá-la. Verificar se o pedido é recuperado e se o chat mostra uma única resposta. Fazer o mesmo no modo reload e com as combinações de versões previstas na matriz. O addon preserva os tempos de envio durante a recarga da interface.
4. Anotar a CPU e a memória dos processos do jogo e da bridge em repouso e durante o mesmo cenário usando o monitor de processos do sistema. Comparar o FPS com e sem o addon ativo sob a mesma carga. A coleta dentro do jogo, sozinha, não atribui uma queda de FPS a um componente específico.

## Interpretação do relatório

| Campo | Significado |
|---|---|
| Send to explicit ACK | Tempo desde a preparação do pedido até um ACK observado pelo addon. Se a resposta chegou antes de um ACK distinto ou o transporte não ofereceu ACK, o contador separado informa a ausência. |
| First explicit ACK / Decode to ACK publication start | Origem da primeira confirmação observada por pedido (recibo ou sinal legado). Com os dois horários fornecidos pela bridge, mede também a preparação do recibo após a decodificação completa. |
| Send to final | Tempo real desde o Send até a primeira resposta terminal observada. Inclui espera do provedor, filas, polling e eventuais reloads. Erros terminais entram na distribuição e têm contagem própria. |
| Provider turnaround | Intervalo do provedor medido pela bridge e retornado com aquela resposta. Só recebe amostras com duração entre zero e o tempo total correspondente. |
| Addon, queue, bridge and polling | Para cada par válido, subtrai a duração do provedor do tempo até a resposta. Os percentis são calculados sobre essas diferenças individuais. Esse intervalo também inclui filas e espera no cliente. Uma bridge antiga pode deixar ambos os campos pareados sem amostras. |
| Send to decoded request | Estimativa do registro do envio no addon até a entrada do pedido completo na bridge, antes da fila. Inclui a transferência e, quando aplicável, a leitura e a remontagem dos fragmentos. |
| Decoded request to reply ready | Tempo na bridge, da entrada do pedido completo até a resposta terminal preparada para persistência e publicação. Inclui fila, preparação, provedor e montagem da resposta. |
| Reply ready to addon read | Estimativa da resposta pronta até o primeiro processamento do resultado no addon. Inclui a publicação nos arquivos, eventuais tentativas posteriores e a espera pela leitura. |
| Reply ready to slot/inbox write start / Slot/inbox write start to addon read | Quando a bridge fornece a marca de publicação, o primeiro trecho mede até o início da escrita que expõe o resultado naquele arquivo. O segundo estima o restante, incluindo a própria escrita e a espera pela leitura. |
| Terminal read via | Conta uma vez a primeira leitura de cada resposta por sinal, consulta agendada ou manual, Inbox no reload, busca de recibo ou outra leitura (por exemplo, conexão). Um slot pode conter respostas de mais de um chat. |
| Repeated terminal records | Releituras de um resultado terminal em snapshots subsequentes. Uma releitura normal do mesmo slot pode incrementar o contador. Verificar visualmente se a resposta foi inserida mais de uma vez no histórico. |
| No terminal yet / cancelled | Pedidos em aberto ao gerar o relatório e cancelamentos locais. Ao terminar a rodada, aguardar os pedidos esperados e copiar também o número de falhas. |
| Payload | Bytes do texto efetivamente entregue ao transporte e do campo de contexto antes da codificação. O cabeçalho e a expansão visual da faixa ficam fora dessa contagem. |
| Strip visible / Largest painted frame / Visible pulses | Por pedido em modo pixel, duração total de todos os intervalos visíveis até a consulta do relatório, maior área pintada em pixels físicos e quantidade de pulsos. Um quadro com vários pedidos conta para cada pedido presente. Um redesenho contínuo conta como o mesmo pulso. |
| Strip appearances by record / Reply slots consumed | Inícios de exposição por tipo de registro, inclusive controles sem mensagem no chat, e total de slots carregados com sucesso durante a coleta. |
| FPS / memória | FPS a cada segundo durante a coleta, separado conforme haja uma pergunta pendente. O p5 mostra quedas de FPS. Quando o cliente fornece a estatística, a memória em KiB é a última leitura disponível para o addon no início e na consulta. |

A coleta dura até duas horas. Guarda os primeiros 256 envios, informa quantos ficaram de fora e limita o FPS às últimas 600 amostras de cada estado. Uma mudança de personagem, sessão de addon ou relógio invalida a continuação da coleta. Enquanto está ativa, a SavedVariable guarda os identificadores necessários para correlacionar solicitações após reload. O texto das perguntas, nomes dos personagens e conteúdo das respostas ficam fora da coleta. Ao parar, ficam somente os agregados.

A linha de base do parser local e os testes sintéticos têm métodos e resultados separados. [Medição do transporte](roadmap-transport.md)

### Aceite da faixa e da confirmação no Forever

Com o compartilhamento habitual, iniciar uma coleta depois de estabelecer a conexão. Trocar um equipamento, aceitar uma missão ou alterar o saldo sem enviar uma pergunta. Conferir se a tela continua limpa e abrir `/azermind bench status` para comparar as contagens de aparições por tipo. Fazer a mesma pergunta curta duas vezes, aguardando cada resposta. Comparar o tamanho do contexto, o ACK, a exposição acumulada e o consumo de slots. Encerrar com `/azermind bench stop` e usar as séries de 20 envios do roteiro acima para avaliar o alvo de p95 de 500 ms em mensagens de um quadro. Para multipart, guardar outra série. A área mede os pixels pintados pelo addon durante o tempo de exibição do quadro; sobreposição por outras janelas ou minimização exigem observação no jogo.

## Primeira coleta no Forever

Relatório enviado pelo jogador. Cliente 1.60.1, build 71139, modo pixel, janela de 45,7 s. Um pedido acompanhado e nenhum excluído pelo limite de coleta. O relatório não identifica o modelo do provedor.

| Medida | Resultado observado |
|---|---|
| Entrega | 1 concluído, 0 erros, 0 cancelamentos, 0 pendentes. Nenhum ACK explícito observado. |
| Tempo até a resposta | 11.697 ms, dos quais 8.691 ms no provedor e 3.006 ms de tempo restante pareado. Para estas medidas, p50 e p95 representam o mesmo envio. |
| Volume | Pergunta de 5 B e contexto de 3.292 B. |
| Recuperação | 0 reenvios, 0 registros terminais repetidos, 0 chegadas após cancelamento, 0 acionamentos de fallback. |
| FPS sem pedido pendente | 17 amostras, p5 44,4, p50 135,2, p95 140,2. |
| FPS com pedido pendente | 6 amostras, p5 106,4, p50 113,6, p95 136,6. |
| Memória do addon | 2.714 KiB nas leituras em cache do início e do fim. |

## Segunda coleta no Forever

Cliente 1.60.1, build 71139. Em 303,3 s, os 17 pedidos em modo pixel terminaram sem erro. Nenhum foi excluído, cancelado ou ficou pendente. O addon não observou ACK explícito em nenhum deles. Não houve reenvio, registro terminal repetido, chegada após cancelamento ou fallback.

| Medida | Amostras | p50 | p95 |
|---|---:|---:|---:|
| Envio até a resposta final | 17 | 11.136 ms | 16.444 ms |
| Tempo do provedor | 17 | 5.908 ms | 7.852 ms |
| Tempo restante, calculado por pedido | 17 | 4.986 ms | 9.061 ms |
| Pergunta | 17 | 15 B | 15 B |
| Contexto | 17 | 3.293 B | 3.293 B |
| FPS sem pedido pendente | 45 | 132,4 | 143,8 |
| FPS com pedido pendente | 105 | 129,2 | 143,4 |

O p5 de FPS foi 56,7 em repouso e 97,6 durante pedidos. A memória em cache indicou 2.714 KiB no início e no fim. O método de percentis usa o teto da posição, portanto o p95 de 17 tempos corresponde ao maior valor observado em cada série. Cada percentil do tempo restante é calculado sobre diferenças pareadas.

A próxima investigação é distinguir o tempo para a bridge ler a faixa do tempo para o addon exibir a resposta já publicada. O addon verifica o sinal de resposta e também agenda consultas aos 5, 10 e 16 segundos, entre outras. Esta coleta não registra qual mecanismo entregou cada resposta. As coletas de 1 e 17 pedidos foram mantidas separadas.

## Coleta por etapa

Atualizar o cliente e os módulos `AzerMind.lua` e `Bench.lua`; usar `/reload`. Uma primeira pergunta entre `/azermind bench start` e `/azermind bench stop` deve produzir uma amostra em cada uma das três etapas e uma leitura terminal. A separação funciona sem ACK explícito. Para comparar com os 17 envios anteriores, manter o modo pixel e o mesmo provedor, modelo, pergunta e configuração de contexto.

Durante a coleta, a bridge inclui dois instantes em milissegundos do relógio local na resposta. Eles acompanham o mesmo registro durante reenvios. O addon dispõe de segundos inteiros no relógio local e de tempo decorrido fracionário. Para cada pedido, combina as janelas de início e fim com a ordem dos eventos e usa o ponto médio do intervalo compatível. Em condições de relógio local estável, a incerteza de quantização de cada etapa estimada é de até aproximadamente 0,5 s. A etapa intermediária usa diretamente os dois instantes da bridge. Tempos ausentes, invertidos ou incompatíveis ficam fora das três distribuições; as demais métricas continuam válidas. Os três valores somam o total **por pedido**; seus percentis podem corresponder a envios diferentes.

### Primeira medição das três etapas no jogo

Forever 1.60.1, build 71139, janela de 23,1 s. Um pedido pixel de 15 B com 3.317 B de contexto. Um concluído, nenhum excluído, nenhum erro, cancelamento, pedido pendente, reenvio, registro terminal repetido, chegada após cancelamento ou fallback. Sem ACK explícito. A consulta agendada leu a resposta uma vez. Os demais caminhos de leitura registraram zero.

| Etapa | Tempo |
|---|---:|
| Envio até a decodificação completa (estimativa) | 2.801 ms |
| Processamento na bridge até a resposta pronta | 7.999 ms |
| ↳ Dos quais, no provedor | 7.725 ms |
| Resposta pronta até leitura (estimativa, inclui publicação) | 324 ms |
| Total observado | 11.124 ms |

Tempo fora do provedor: 3.399 ms, incluindo 274 ms de processamento interno. FPS sem pedido pendente (5 amostras): p5 60,2, p50 95,5, p95 126,2. Com pedido pendente (6 amostras): p5 100,3, p50 120,2, p95 127,6. Memória em cache: 3.191 KiB no início e no fim.

O contexto ultrapassou sozinho o limite de 2.392 B por quadro. O envio usa fragmentos de até 1.100 B e alterna o fragmento a cada 750 ms. Esses parâmetros justificam comparar um envio de quadro único com um multipart sob as mesmas condições. Ainda não há amostras por etapa para os 17 pedidos da coleta anterior.

### Comparação com contexto reduzido no Forever

Mesmo build 71139 e pergunta de 15 B. A coleta com contexto de 116 B durou 14,1 s e concluiu um pedido por pixel, sem erro, repetição ou fallback. A leitura da resposta ocorreu na consulta agendada, assim como na coleta com contexto maior.

| Etapa | Contexto de 3.317 B (1 pedido) | Contexto de 116 B (1 pedido) |
|---|---:|---:|
| Envio até decodificação (estimativa) | 2.801 ms | 174,5 ms |
| Decodificação até resposta pronta | 7.999 ms | 6.854 ms |
| Parcela da etapa anterior no provedor | 7.725 ms | 6.578 ms |
| Resposta pronta até leitura no addon (estimativa, inclui publicação) | 324 ms | 3.214,5 ms |
| Envio até resposta final | 11.124 ms | 10.243 ms |
| Total fora do provedor | 3.399 ms | 3.665 ms |

Com contexto reduzido, a bridge terminou de decodificar o pedido cerca de 2,63 s mais cedo. O intervalo entre a resposta pronta e a leitura aumentou cerca de 2,89 s. Fora do provedor, o pedido menor levou 266 ms a mais. Para avaliar a variação, repetir a mesma pergunta no mesmo chat e provedor em ambas as condições. O relatório atual agrupa o tempo de publicação com a espera pela leitura.

Na segunda coleta de contexto reduzido (25 s, dois pedidos de 15 B com contexto de 116 B), ambos concluíram via pixel, sem erro, repetição ou fallback. Os dois resultados finais chegaram pela leitura agendada. Com duas amostras, os valores abaixo são os extremos observados por métrica.

| Etapa | Menor tempo | Maior tempo |
|---|---:|---:|
| Envio até decodificação (estimativa) | 60 ms | 123 ms |
| Decodificação até resposta pronta | 5.826 ms | 5.958 ms |
| Parcela da etapa anterior no provedor | 5.546 ms | 5.672 ms |
| Resposta pronta até leitura no addon (estimativa, inclui publicação) | 331 ms | 5.983 ms |
| Envio até resposta final | 6.412 ms | 11.869 ms |

Nas duas coletas com 116 B, os três pedidos concluíram por leitura agendada. O addon agenda as primeiras consultas para 5, 10 e 16 s após o envio e verifica os prazos em ticks de 2 s (`ScheduleNextPoll` em `addon/AzerMind/AzerMind.lua`). Isso permite que uma resposta disponível logo após uma consulta aguarde a seguinte. Para atribuir o atraso observado, ainda é preciso identificar quando a bridge terminou de publicar a resposta para o addon.

### Perfil compacto com ACK explícito no Forever

Build 71139, 184,3 s, quatro perguntas por pixel. Todas terminaram com recibo explícito, sem erro, cancelamento, retry ou fallback. Houve um pulso de pergunta por envio. Com quatro amostras, o p95 do relatório corresponde ao maior valor observado em cada métrica.

| Métrica | p50 | p95 |
|---|---:|---:|
| Exposição da faixa por pergunta | 402 ms | 404 ms |
| Maior área pintada por pergunta | 2.284 px² | 3.544 px² |
| Envio até recibo explícito | 603 ms | 605 ms |
| Decodificação até início da publicação do ACK | 1 ms | 2 ms |
| Pergunta / contexto anexado | 86 / 44 B | 86 / 164 B |
| Resposta final no addon | 6.974 ms | 24.755 ms |
| Provedor | 6.030 ms | 17.453 ms |
| Resposta pronta até início da escrita | 14 ms | 20 ms |
| Início da escrita até leitura (estimativa) | 943,5 ms | 6.468 ms |

As quatro respostas finais chegaram pela consulta agendada. Foram consumidos 17 slots e observados três registros terminais repetidos nas leituras de snapshots. O contador visual separou quatro aparições de pergunta e 12 de contexto. Ele soma aparições por registro, inclusive quando um registro reaparece, e agrupa eventos do personagem e mudanças de permissão. O relatório agregado não inclui saldo, observação visual do jogador, nem a divisão desses pulsos entre chat ocioso e ocupado.

Após a coleta, o jogador confirmou que o saldo informado pelo AzerMind depois da venda correspondia ao da mochila. Ele não conseguiu distinguir se a faixa apareceu durante a venda ou no envio da pergunta seguinte.

Na coleta isolada da compra com o chat ocioso (build 71139, 14,2 s), o benchmark registrou zero perguntas, zero aparições da faixa em todas as categorias e zero slots consumidos. Esse ensaio confirma o comportamento visual durante a compra. A atribuição das 12 aparições da coleta anterior continua indeterminada.

### Série ampliada de perguntas curtas no Forever

Relatório do jogador, cliente 1.60.1 build 71139, modo pixel. Em 300,9 s, os 25 pedidos registrados receberam recibo explícito e resposta final. Zero erros, cancelamentos, pedidos pendentes, amostras excluídas, reenvios, fallback e chegadas após cancelamento. A faixa apareceu 25 vezes por registros de pergunta e zero por contexto, conexão, controle ou outros.

| Métrica | p50 | p95 |
|---|---:|---:|
| Exposição da faixa por pedido | 404 ms | 406 ms |
| Maior área pintada por pedido | 1.408 px² | 3.788 px² |
| Pulsos visíveis por pedido | 1 | 1 |
| Pergunta / contexto | 14 / 44 B | 14 / 267 B |
| Envio até recibo | 602 ms | 606 ms |
| Decodificação até início de publicação do recibo | 1 ms | 2 ms |
| Envio até resposta final | 10.400 ms | 11.426 ms |
| Provedor | 5.202 ms | 7.528 ms |
| Tempo residual pareado | 3.239 ms | 6.391 ms |
| Envio até decodificação (estimativa) | 245,5 ms | 544 ms |
| Decodificação até resposta pronta | 5.602 ms | 7.985 ms |
| Resposta pronta até leitura (estimativa) | 2.476 ms | 5.601 ms |
| Resposta pronta até início da escrita | 52 ms | 84 ms |
| Início da escrita até leitura (estimativa) | 2.422 ms | 5.528 ms |

As 25 respostas finais foram lidas por consulta agendada. Houve 66 slots consumidos e três releituras de registros terminais nos snapshots. FPS em repouso (20 amostras) p5/p50/p95 de 69,1/144,0/144,0. Durante pedidos (130 amostras), 139,8/143,8/144,0. Memória em cache de 2.532 KiB no início e no fim. A exposição p95 ficou 94 ms abaixo do alvo para perguntas curtas. Os dados de multipart e recuperação serão avaliados em coletas separadas.

### Série ampliada multipart no Forever

Cliente 1.60.1, build 71139. Em 287,7 s, 21 dos 21 pedidos por pixel receberam recibo explícito e resposta final, sem exclusões, erros, cancelamentos, pedidos pendentes, reenvios ou fallback.

| Métrica | p50 | p95 |
|---|---:|---:|
| Pergunta / contexto | 3.044 / 44 B | 3.044 / 44 B |
| Pulsos por pedido | 3 | 3 |
| Faixa visível por pedido | 1.213 ms | 1.226 ms |
| Maior área pintada por pedido | 23.928 px² | 23.928 px² |
| Envio até ACK | 1.620 ms | 1.630 ms |
| Decodificação até início de publicação do recibo | 1 ms | 2 ms |
| Envio até resposta final | 10.468 ms | 11.876 ms |
| Provedor | 5.554 ms | 7.212 ms |
| Tempo residual pareado | 5.048 ms | 6.392 ms |
| Envio até decodificação (estimativa) | 1.263 ms | 1.560,5 ms |
| Decodificação até resposta pronta | 6.006 ms | 7.657 ms |
| Resposta pronta até leitura (estimativa) | 3.405,5 ms | 4.827,5 ms |
| Resposta pronta até início da escrita | 40 ms | 65 ms |
| Início da escrita até leitura (estimativa) | 3.362,5 ms | 4.759,5 ms |

Foram 63 aparições de pergunta e uma de contexto. O agregado não localiza essa aparição no tempo. Vinte respostas foram lidas pela consulta agendada e uma pela consulta do recibo. Foram consumidos 63 slots, com zero registros terminais repetidos e zero chegadas após cancelamento. FPS ocioso (19 amostras) p5/p50/p95 de 44,3/136,7/144,0. FPS ocupado (124 amostras) de 91,3/119,2/142,4. Memória em cache de 3.842 KiB no início e no fim.

### Recuperação por reload no Forever, 30/11/2026

Cliente 1.60.1, build 71139. Na coleta de 61,8 s, os dois pedidos por pixel tiveram recibo explícito e resposta final, ambas lidas pelo Inbox ao recarregar a interface. Houve um pulso por pergunta (410 ms p50, 412 ms p95), zero aparições de contexto e quatro de conexão. A coleta anterior com um pedido registrou 18 aparições de contexto após o envio. Nesta coleta, os dois pedidos tinham 25 B de pergunta e 44 B de contexto.

O ACK levou 603 ms p50 e 606 ms p95. A resposta final levou 6,60 s p50 e 7,17 s p95. As etapas entre decodificação, publicação e leitura ficaram sem amostras. Foram consumidos seis slots. O benchmark contou quatro releituras de registros terminais em snapshots, zero erros, cancelamentos, reenvios ou fallbacks, e nenhum pedido pendente ao final.

O jogador também confirmou o teste de saldo após uma compra com a continuação “e agora?” no mesmo chat. O ensaio de interrupção está registrado abaixo.

### Interrupção durante uma resposta no Forever, 30/11/2026

A captura das 04:20 mostra a pergunta sobre Maraudon (pedido 498 no histórico local) seguida de uma mensagem de sistema informando que o companion parou durante a chamada ao provedor e orientando o jogador a reenviar. O histórico do companion registra o reenvio da mesma pergunta no mesmo chat (pedido 499) e uma resposta do assistente para esse ID.

No build 71139, em 181,7 s, os dois pedidos por pixel receberam recibo explícito. O primeiro terminou com o erro de interrupção esperado e o segundo com sucesso. Ambos os resultados foram lidos por consulta agendada. Ficaram zero pedidos pendentes, zero reenvios automáticos e zero fallbacks. O benchmark contou 13 slots consumidos e uma releitura de registro terminal.

No único pedido com tempos pareados, foram 47,550 s até o resultado, 32,178 s no provedor e 15,372 s no restante do fluxo. A resposta ficou pronta 20 ms antes do início da escrita e o addon a leu aproximadamente 10,021 s após o início da escrita. Nos dois pedidos, os contextos mediram 44 B e 5.800 B. Houve 16 aparições de pergunta e nove de contexto. O agregado não identifica o evento que originou essas nove aparições.

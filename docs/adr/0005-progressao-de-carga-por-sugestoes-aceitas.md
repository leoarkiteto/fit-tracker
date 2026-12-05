# 0005 — Progressão de carga por Sugestões aceitas pelo usuário

- Status: aceito
- Data: 2026-12-05

## Contexto

O FitTracker passa a sugerir a carga planejada de cada exercício com carga a partir das Execuções e do Esforço do exercício (fácil, moderado, difícil). Era preciso decidir quem calcula a sugestão, se ela é guardada ou recalculada, o que acontece quando o usuário a aceita e como reconhecer "o mesmo exercício" entre Execuções. Hoje editar um Treino gera um id novo para todos os exercícios (`workout/service/update.go`), o que quebraria qualquer vínculo entre um exercício, seu histórico e sua sugestão.

## Decisão

- A Sugestão de carga é calculada por uma **regra determinística** na API, sem IA: subir um Passo de carga com Esforço fácil e todas as séries planejadas cumpridas, ou com moderado e séries cumpridas em duas Execuções seguidas com a mesma carga planejada; descer com difícil e séries não cumpridas; nos outros casos, manter (manter não gera sugestão). O Passo é 2,5 kg para membros superiores e abdômen e 5 kg para pernas e glúteos; uma descida que levaria a carga a 0 ou menos vira manter.
- A Sugestão de carga é **gravada** ao finalizar a Execução, com a carga anterior, a sugerida, o motivo e o estado: pendente, aceita, recusada ou descartada. Há no máximo uma pendente por exercício.
- **Aceitar muda a carga planejada do Treino**; recusar não muda nada. O histórico não é tocado: cada Execução já guarda o que estava planejado (ADR 0003).
- A pendente é descartada quando uma Execução mais nova gera outra sugestão para o exercício, quando a carga, as séries ou as repetições dele são editadas, ou quando ele é excluído.
- "O mesmo exercício" é o exercício do mesmo Treino, pelo seu id. Para isso, **editar um Treino preserva o id dos exercícios existentes**; só exercícios novos recebem id novo.

## Opções consideradas

- **Sugestão pela IA (Ollama):** descartada, porque o resultado não é previsível nem testável e exige o Ollama ativo.
- **Recalcular a sugestão a cada leitura, sem gravar:** descartada, porque uma sugestão recusada voltaria a aparecer e não haveria histórico das decisões.
- **Preencher a carga sugerida na próxima sessão sem aceite:** descartada; o Treino continua sendo a fonte da verdade e só muda com o consentimento do usuário.
- **Reconhecer o exercício pelo nome entre Treinos:** descartada, porque mistura contextos diferentes (séries, reps, ordem) e quebra ao renomear.

## Consequências

- Execuções gravadas antes desta mudança apontam para ids de exercícios que já foram trocados; a progressão desses exercícios começa do zero.
- O caminho de edição do Treino deixa de apagar e recriar exercícios com ids novos, e precisa comparar carga, séries e repetições para descartar sugestões pendentes.
- Mudar a regra ou o Passo não altera Sugestões já gravadas; só as próximas.

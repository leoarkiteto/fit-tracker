# 0003 — Histórico de execução imutável e desacoplado do Treino

- Status: aceito
- Data: 2026-12-04

## Contexto

A Execução de treino passa a registrar Séries executadas, que vão alimentar os futuros agentes de IA (progressão, prevenção de lesões, treinos adaptativos). Hoje `CompletedWorkouts.workout_id` tem `ON DELETE CASCADE`, então excluir um Treino apaga o histórico dele. Além disso, editar um Treino apaga e reinsere todos os seus exercícios (`workoutRepository.go`), e uma referência por `exercise_id` ficaria órfã.

## Decisão

- Cada Série executada guarda um **snapshot** do exercício como estava planejado: nome, grupo muscular, reps e carga. O `exercise_id` fica só como referência fraca, sem chave estrangeira.
- O vínculo entre a Execução de treino e o Treino deixa de ter `ON DELETE CASCADE`: excluir um Treino preserva as Execuções dele.
- Depois de finalizada, uma Execução de treino é **imutável**: não pode ser editada nem excluída.

## Opções consideradas

- **Referenciar só o exercício e o treino (normalizado):** descartada, porque o histórico mudaria ou se perderia a cada edição do Treino, e o "planejado × realizado" de uma data passada deixaria de ser reconstituível.
- **Exclusão lógica do Treino (soft delete):** descartada, porque mantém o acoplamento e espalha filtros de "não excluído" por todo o slice de treinos.

## Consequências

- Os nomes dos exercícios ficam duplicados no histórico. É intencional: o histórico descreve o que aconteceu naquele dia.
- Pode existir uma Execução cujo `workout_id` não aponta para nenhum Treino; quem lê o histórico precisa tolerar isso.
- Corrigir um erro numa execução já finalizada exigirá uma decisão nova (edição, exclusão ou anotação).

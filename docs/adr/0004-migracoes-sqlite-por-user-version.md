# 0004 — Migrações versionadas do SQLite por `PRAGMA user_version`

- Status: aceito
- Data: 2026-12-04

## Contexto

O schema é aplicado na inicialização apenas com `CREATE TABLE IF NOT EXISTS` (`pkg/database/database.go`), então nenhuma mudança em tabela existente chega a bancos já criados. A ADR 0002 contornou isso com um marcador justamente por falta de ferramenta de migração. A ADR 0003 exige adicionar colunas a `CompletedWorkouts` e remover o seu `ON DELETE CASCADE`, o que no SQLite só é possível reconstruindo a tabela.

## Decisão

Adotar uma lista ordenada de passos de migração em Go, dentro de `pkg/database`, aplicados na inicialização depois do schema base. A versão atual fica em `PRAGMA user_version`; um banco novo passa por todos os passos.

Cada passo roda em uma conexão dedicada e segue esta ordem:

1. Desliga `foreign_keys` fora da transação.
2. Abre a transação e executa o passo. Uma reconstrução segue o procedimento documentado do SQLite: cria a tabela nova, copia os dados, apaga a antiga e renomeia.
3. Roda `PRAGMA foreign_key_check` **apenas nas tabelas que o passo cria ou reconstrói**, para que órfãos antigos em outras tabelas não impeçam a API de subir. Qualquer violação desfaz o passo.
4. Grava `PRAGMA user_version` **dentro da transação**, para que uma queda nunca reexecute um passo já aplicado.
5. Faz o commit e religa `foreign_keys`.

As chaves estrangeiras ficam ligadas em todas as conexões pelo DSN (`_pragma=foreign_keys(1)`), e não por um `PRAGMA` executado numa única conexão do pool.

Uma reconstrução pode descartar linhas que já eram inalcançáveis pela API (por exemplo, execuções de um perfil excluído) e registra no log quantas descartou. Isso não contradiz a ADR 0003: ela proíbe excluir uma execução pela API, e essas linhas não pertencem mais a nenhum perfil.

## Opções consideradas

- **Ferramenta externa (goose, golang-migrate):** descartada por enquanto, porque adiciona uma dependência e um passo de execução para um banco local de um único processo.
- **Recriar o banco em desenvolvimento:** descartada, porque perde dados e não resolve o problema para quem já usa o app.

## Consequências

- Toda mudança de schema futura vira um passo novo na lista; os passos existentes nunca são editados.
- O marcador da ADR 0002 pode virar `NULL` com um passo de migração, se for desejado.

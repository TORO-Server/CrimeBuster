# 認可判定の試験ベクタ

コネクタの認証 (`internal/connector/authz.go` の `Authz.Check`) の判定は、auth・api・mcp と同じ規則に従います。
規則の正本は TORO-Auth の `spec/authz` (Lean の仕様と証明) で、そこから作った試験ベクタで、このコネクタの実装と照合します。

- ベクタ: `internal/connector/testdata/authz-shared.json` (TORO-Auth の `tests/vectors/authz-shared.json` の写し。手で編集しない)
- 読んで確かめる試験: `internal/connector/authz_vectors_test.go` (`CONNECTOR_REQUIRE_LIVE_ROLES` が true と false の両方)

仕様が変わったら、TORO-Auth のベクタをそのまま写して、試験を通してください。
試験が失敗したときは、このコネクタの判定が仕様と食い違っています。仕様を正として直してください。詳しくは TORO-Auth の `docs/authz-spec.md`。

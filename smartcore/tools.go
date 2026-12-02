//go:build tools

// Файл не участвует ни в одной сборке: тег `tools` не передаёт ни один
// скрипт. Он существует только для того, чтобы `github.com/sagernet/gomobile`
// оставался в go.mod этого модуля.
//
// Причина: `gomobile bind` запускает gobind в рабочем каталоге модуля, а тот
// резолвит служебный пакет через `packages.Load` без собственного каталога
// (`packageDir("github.com/sagernet/gomobile/bind")`), то есть из графа
// зависимостей smartcore. `writeGoMod` в форке gomobile не вызывается, поэтому
// без объявленной зависимости привязка падает с
// «no Go package in github.com/sagernet/gomobile/bind».
//
// `go mod tidy` рассматривает файлы под любыми тегами, так что требование не
// будет вычищено при сопровождении go.mod.
package smartcore

import _ "github.com/sagernet/gomobile/bind"

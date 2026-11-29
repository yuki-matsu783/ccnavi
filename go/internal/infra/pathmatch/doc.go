// Package pathmatch は、書き込み先・削除先までの道にリンク（シンボリックリンクと junction）があるかを調べる。
// 道をたどってリンクを探す判定は、必ずここを通す。ルールの glob を式にするのは TranslateGlob（glob.go）。
// 入口は IsLink・HasLink・Scan・FirstLink・Escapes。glob の翻訳は TranslateGlob・TranslateFnmatch、区切りの式は AnySeparator。
package pathmatch

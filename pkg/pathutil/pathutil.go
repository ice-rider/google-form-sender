package pathutil

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// PathForNode возвращает путь к узлу в виде слайса индексов (от корня)
func PathForNode(n *html.Node) []int {
	var path []int
	for n != nil {
		if n.Parent != nil {
			idx := 0
			for child := n.Parent.FirstChild; child != nil; child = child.NextSibling {
				if child == n {
					break
				}
				if child.Type == html.ElementNode && child.Type == n.Type {
					idx++
				}
			}
			path = append([]int{idx}, path...)
		}
		n = n.Parent
	}
	return path
}

// SelectorFromPath строит CSS-селектор по пути индексов
func SelectorFromPath(node *html.Node, path []int) string {
	if node == nil {
		return ""
	}
	parts := []string{}
	current := node
	pathIndex := len(path) - 1

	for current != nil {
		if current.Type == html.ElementNode {
			tag := current.Data
			if pathIndex >= 0 && path[pathIndex] > 0 {
				tag = fmt.Sprintf("%s:nth-child(%d)", tag, path[pathIndex]+1)
			}
			parts = append([]string{tag}, parts...)
			pathIndex--
		}
		current = current.Parent
	}
	return strings.Join(parts, " > ")
}

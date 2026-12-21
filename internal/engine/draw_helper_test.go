package engine

import "github.com/bluespada/ranch/pkg/element"

func (e *Engine) draw(root func(Frame) element.Element) error {
	return e.drawPlan(root, Plan{Full: true}, true)
}

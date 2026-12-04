package chat

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestParseMarkdownBlocks(t *testing.T) {
	md := "Introdução:\n\n| Coluna A | Coluna B | Coluna C |\n| --- | :---: | ---: |\n| Val 1 | Val 2 | Val 3 |\n| Foo | Bar | Baz |\n\n```go\n// | não é tabela |\nfmt.Println(\"ok\")\n```\n\nConclusão final."
	blocks := parseMarkdownBlocks(md)
	if len(blocks) != 4 {
		t.Fatalf("expected 4 blocks (prose, table, code, prose), got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].Kind != mdBlockProse || blocks[0].Text != "Introdução:" {
		t.Fatalf("unexpected block[0]: %+v", blocks[0])
	}
	if blocks[1].Kind != mdBlockTable || len(blocks[1].Headers) != 3 || len(blocks[1].Rows) != 2 {
		t.Fatalf("unexpected block[1]: %+v", blocks[1])
	}
	if blocks[2].Kind != mdBlockCode || blocks[2].Lang != "go" {
		t.Fatalf("unexpected block[2]: %+v", blocks[2])
	}
	if blocks[3].Kind != mdBlockProse || blocks[3].Text != "Conclusão final." {
		t.Fatalf("unexpected block[3]: %+v", blocks[3])
	}
}

func TestResponsiveTableAndFitWidthResize(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	md := "Resumo:\n\n| Serviço | Status | Observações detalhadas sobre o comportamento |\n| --- | --- | --- |\n| API | OK | Funcionando normalmente em Linux e Windows |\n| Worker | OK | Sem cortes em tela cheia |"
	body := buildMarkdownBody(md)

	list := newFitWidthVBox(8, nil, body)
	if list.MinSize().Width != 0 {
		t.Fatalf("expected fitWidthVBox MinSize().Width == 0 to avoid VScroll clipping, got %v", list.MinSize().Width)
	}

	// Simulate normal split width -> fullscreen width -> narrow width transitions.
	for _, w := range []float32{640, 1920, 480} {
		list.Resize(fyne.NewSize(w, 800))
		if body.Size().Width != w {
			t.Fatalf("at width %v: expected body width %v, got %v", w, w, body.Size().Width)
		}
		if list.MinSize().Height <= 0 {
			t.Fatalf("at width %v: expected positive height, got %v", w, list.MinSize().Height)
		}
	}
}

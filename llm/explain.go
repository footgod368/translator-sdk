package llm

import (
	"context"
	"fmt"
	"strings"
)

const (
	llmExplainSystemPrompt = "你是英汉学习词典编写助手。输出必须是克制、准确、非口语化的 Markdown 词条，不要寒暄，不要教学式引导。"
	llmExplainPromptFormat = "请为单词“%s”生成词典式条目。\n\n" +
		"要求：\n" +
		"1. 第一行必须是：# %s 单词详解\n" +
		"2. 使用以下二级标题，按顺序输出；缺失信息可省略对应小节：## 词性与词义、## 发音、## 用法与例句、## 近义词辨析、## 词源、## 衍生词。\n" +
		"3. “词性与词义”必须把词性和词义写在同一行，每个词性单独一行，格式尽量接近：n. ... / v. ... / adj. ... / adv. ...，不要再拆成“词性”和“核心含义”两个部分。\n" +
		"4. 词义行应优先使用紧凑词典写法，例如：n. <非正式>朋友；<美，非正式>老兄，兄弟；伙伴，搭档。\n" +
		"5. “发音”独立成节；如果音标不确定，可以省略，不要编造。\n" +
		"6. “用法与例句”优先用 Markdown 表格，列为“搭配 | 例句”；例句尽量附中文释义。\n" +
		"7. “近义词辨析”优先用 Markdown 表格，列为“单词 | 含义 | 关键词”，对比 2-4 个易混词。\n" +
		"8. “词源”简洁准确；“衍生词”用无序列表，给出词性和简短释义。\n" +
		"9. 不要输出“好的”“下面来讲解”“我们来看看”等开场白，不要编造不确定信息。"
)

// ExplainWord generates a Markdown dictionary entry.
func (p *DeepSeek) ExplainWord(ctx context.Context, word string) (string, error) {
	req, err := explanationRequest(word)
	if err != nil {
		return "", err
	}
	return p.Chat(ctx, req)
}

// ExplainWordStream generates the same entry as a stream of deltas.
// The caller must close the stream after use.
func (p *DeepSeek) ExplainWordStream(ctx context.Context, word string) (Stream, error) {
	req, err := explanationRequest(word)
	if err != nil {
		return nil, err
	}
	return p.ChatStream(ctx, req)
}

func explanationRequest(word string) (Request, error) {
	if strings.TrimSpace(word) == "" {
		return Request{}, fmt.Errorf("word is required")
	}
	return Request{
		SystemPrompt: llmExplainSystemPrompt,
		UserPrompt:   fmt.Sprintf(llmExplainPromptFormat, word, word),
	}, nil
}

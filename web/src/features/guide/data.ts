/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

/**
 * 新手接入引导页（/guide）静态内容与配置数据。
 * 页面文案为中文常量，不读取 i18n 语言包。
 */

/** 字段取值类型：基于当前站点 origin 在渲染时拼装 */
export type EndpointKind =
  | 'origin'
  | 'origin-v1'
  | 'chat-endpoint'
  | 'placeholder'

export interface GuideField {
  /** 字段名（如 API 地址 / API 密钥） */
  label: string
  kind: EndpointKind
  /** placeholder 类型下的静态值 */
  staticValue?: string
  /** 字段下方的补充说明 */
  hint?: string
}

export interface ClientGuide {
  id: string
  name: string
  intro: string
  /** 图形界面操作步骤（有序列表） */
  steps: string[]
  /** 需要填写的字段 */
  fields: GuideField[]
  /** 注意事项 */
  note?: string
}

export const TOKEN_PLACEHOLDER = 'sk-在这里粘贴你的令牌'
export const MODEL_PLACEHOLDER = '在这里替换为模型广场的模型ID'

export const CLIENTS: ClientGuide[] = [
  {
    id: 'cherry-studio',
    name: 'Cherry Studio',
    intro: '桌面端图形化客户端，适合日常对话、模型对比与收藏管理。',
    steps: [
      '打开 Cherry Studio，进入「设置」→「模型服务」。',
      '点击「添加服务商」，选择 OpenAI 兼容（自定义）类型。',
      '在下方填入 API 地址与 API 密钥，保存后回到模型列表。',
      '点击「管理」或「获取模型列表」，拉取本站可用模型即可对话。',
    ],
    fields: [
      { label: 'API 地址', kind: 'origin-v1', hint: '部分版本也可只填域名，以客户端说明为准。' },
      { label: 'API 密钥', kind: 'placeholder', staticValue: TOKEN_PLACEHOLDER },
    ],
    note: '若模型列表为空，请先确认令牌所属分组与模型广场在售模型一致。',
  },
  {
    id: 'chatbox',
    name: 'Chatbox',
    intro: '轻量对话客户端，支持 OpenAI 兼容接口接入。',
    steps: [
      '打开 Chatbox，进入「设置」→「模型提供方」。',
      '选择「OpenAI API 兼容」类型。',
      '按你所用版本的提示填写 API 域名 / Host 与 API Key。',
      '在模型列表中选择一个可用模型后开始对话。',
    ],
    fields: [
      { label: 'API Host（带 /v1）', kind: 'origin-v1' },
      { label: 'API Host（不带 /v1）', kind: 'origin', hint: '自动补全 /v1/chat/completions 的版本填这个域名。' },
      { label: 'API Key', kind: 'placeholder', staticValue: TOKEN_PLACEHOLDER },
    ],
    note: '不同版本 Chatbox 对 Host 的处理不同：自动补全接口路径的版本填不带 /v1 的域名，否则填带 /v1 的地址，两个地址都已放在上方供你按提示复制。',
  },
  {
    id: 'nextchat-lobe',
    name: 'NextChat / LobeChat',
    intro: '网页端聊天工具，支持自定义接口地址与自定义模型名。',
    steps: [
      '打开客户端设置中的「自定义接口 / 自定义模型」入口。',
      '填入接口地址与 API Key。',
      '在自定义模型名中填写模型广场的模型 ID。',
      '保存后在对话页选择对应模型即可使用。',
    ],
    fields: [
      { label: '接口地址', kind: 'origin-v1' },
      { label: '接口地址（仅域名）', kind: 'origin', hint: '仅填域名的版本使用这个。' },
      { label: 'API Key', kind: 'placeholder', staticValue: TOKEN_PLACEHOLDER },
      { label: '模型名', kind: 'placeholder', staticValue: MODEL_PLACEHOLDER },
    ],
  },
  {
    id: 'cline-roo',
    name: 'Cline / Roo Code（VS Code 插件）',
    intro: 'VS Code 编程助手插件，适合在编辑器里调用模型写代码、改代码。',
    steps: [
      '在 VS Code 扩展市场安装 Cline 或 Roo Code 插件。',
      '打开插件设置，API Provider 选择「OpenAI Compatible」。',
      '填写 Base URL 与 API Key，Model ID 手动输入模型广场 ID。',
      '回到对话面板发送需求，插件即按所选模型调用本站接口。',
    ],
    fields: [
      { label: 'Base URL', kind: 'origin-v1' },
      { label: 'API Key', kind: 'placeholder', staticValue: TOKEN_PLACEHOLDER },
      { label: 'Model ID', kind: 'placeholder', staticValue: MODEL_PLACEHOLDER, hint: '模型 ID 必须与模型广场一字不差，建议直接去模型广场复制。' },
    ],
    note: '模型 ID 区分大小写与空格，请勿手写猜测；不确定时先到模型广场 /pricing 核对。',
  },
  {
    id: 'dify',
    name: 'Dify（工作流平台）',
    intro: '在 Dify 中把本站模型作为 LLM 供应商接入，用于工作流与应用编排。',
    steps: [
      '进入 Dify「设置」→「模型供应商」。',
      '安装「OpenAI-API-compatible」插件。',
      '添加模型：模型类型选 LLM，填写模型名称、API Key 与接口地址。',
      '保存后即可在应用与工作流中选择该模型。',
    ],
    fields: [
      { label: '模型类型', kind: 'placeholder', staticValue: 'LLM' },
      { label: '模型名称', kind: 'placeholder', staticValue: MODEL_PLACEHOLDER },
      { label: 'API Key', kind: 'placeholder', staticValue: TOKEN_PLACEHOLDER },
      { label: 'API endpoint URL', kind: 'origin-v1' },
    ],
  },
]

export interface FaqItem {
  question: string
  answer: string
}

export const FAQS: FaqItem[] = [
  {
    question: '提示 401 / invalid token / 无效的令牌 怎么办？',
    answer:
      '先检查复制的令牌是否完整（应以 sk- 开头、没有多余空格或换行）；再到令牌管理页确认该令牌没有被删除或禁用。如果令牌分组已变更或被重置，重新生成一个令牌再试。',
  },
  {
    question: '提示 余额不足 / insufficient quota 怎么办？',
    answer:
      '说明当前令牌剩余额度已用完。请前往充值页使用卡密兑换，或通过在线支付充值，到账后再重新发起请求。',
  },
  {
    question: '提示 无可用渠道 / no available channel 怎么办？',
    answer:
      '通常是该模型暂不支持当前令牌所属分组，或平台暂未开通该模型。可以先到模型广场换一个在售且可用的模型；若需要指定模型，联系站长开通对应分组或渠道。',
  },
  {
    question: '为什么创建的 Key 显示不完整？',
    answer:
      '出于安全考虑，令牌列表默认只展示部分字符。请在令牌列表点击该行的「复制」按钮，复制完整 Key 后再填入客户端，不要手动截图识别。',
  },
  {
    question: '支持 Claude / Gemini 模型吗？',
    answer:
      '只要模型广场里有对应的模型 ID，都可以通过 OpenAI 兼容接口 /v1/chat/completions 调用。注意：Claude 原生客户端若只支持 Anthropic 协议，需要确认客户端本身是否提供自定义 OpenAI 兼容端点；不支持时请使用 OpenAI 兼容客户端。',
  },
  {
    question: '流式输出（打字机效果）没反应？',
    answer:
      '先确认客户端开启了「流式输出 / Stream」开关。本站接口完全兼容 SSE 流式协议；若关闭流式，客户端会等整段回复生成完才一次性显示，看起来就像卡住了。',
  },
  {
    question: '模型 ID 在哪里找？',
    answer:
      '模型广场 /pricing 中每个模型的名称就是调用时的 model 参数。建议直接在模型广场复制模型 ID，避免手写时大小写、空格或连字符出错。',
  },
]

/** 根据当前站点地址生成三个 SDK 代码示例 */
export function buildSnippets(origin: string): {
  language: string
  label: string
  code: string
}[] {
  const baseUrl = `${origin}/v1`
  const chatEndpoint = `${origin}/v1/chat/completions`
  return [
    {
      language: 'python',
      label: 'Python (openai SDK)',
      code: `from openai import OpenAI

client = OpenAI(
    base_url="${baseUrl}",
    api_key="${TOKEN_PLACEHOLDER}",
)

response = client.chat.completions.create(
    model="${MODEL_PLACEHOLDER}",
    messages=[
        {"role": "user", "content": "你好，介绍一下你自己"}
    ],
)

print(response.choices[0].message.content)`,
    },
    {
      language: 'javascript',
      label: 'Node.js (openai SDK)',
      code: `import OpenAI from "openai";

const client = new OpenAI({
  baseURL: "${baseUrl}",
  apiKey: "${TOKEN_PLACEHOLDER}",
});

const response = await client.chat.completions.create({
  model: "${MODEL_PLACEHOLDER}",
  messages: [{ role: "user", content: "你好，介绍一下你自己" }],
});

console.log(response.choices[0].message.content);`,
    },
    {
      language: 'bash',
      label: 'cURL',
      code: `curl ${chatEndpoint} \\
  -H "Content-Type: application/json" \\
  -H "Authorization: Bearer ${TOKEN_PLACEHOLDER}" \\
  -d '{
    "model": "${MODEL_PLACEHOLDER}",
    "messages": [{"role": "user", "content": "你好，介绍一下你自己"}]
  }'`,
    },
  ]
}

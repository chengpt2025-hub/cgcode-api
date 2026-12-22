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
import { Link } from '@tanstack/react-router'
import { Boxes, BookOpen, Sparkles } from 'lucide-react'

import { Footer } from '@/components/layout/components/footer'
import { PublicLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'

import { ClientTabs } from './components/ClientTabs'
import { EndpointCard } from './components/EndpointCard'
import { FaqAccordion } from './components/FaqAccordion'
import { SdkCodeBlocks } from './components/SdkCodeBlocks'
import { StepOverview } from './components/StepOverview'

function SectionHeading({
  title,
  description,
}: {
  title: string
  description?: string
}) {
  return (
    <div className='space-y-1.5'>
      <h2 className='flex items-center gap-2 text-lg font-semibold tracking-tight'>
        <BookOpen className='size-4 text-primary' />
        {title}
      </h2>
      {description && (
        <p className='text-muted-foreground/70 text-sm'>{description}</p>
      )}
    </div>
  )
}

/** 新手接入引导页：注册充值 → 创建令牌 → 客户端 / SDK 接入，公开可访问。 */
export function GuidePage() {
  const origin =
    typeof window !== 'undefined' ? window.location.origin : ''

  return (
    <PublicLayout showMainContainer={false}>
      <div className='mx-auto flex max-w-5xl flex-col gap-12 px-4 py-12 md:px-6'>
        {/* Hero */}
        <section className='space-y-4 text-center'>
          <span className='bg-primary/10 text-primary inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium'>
            <Sparkles className='size-3.5' />
            新手接入教程
          </span>
          <h1 className='text-3xl font-bold tracking-tight md:text-4xl'>
            三步把本站模型接入你的客户端或程序
          </h1>
          <p className='text-muted-foreground/70 mx-auto max-w-2xl text-sm leading-relaxed'>
            不需要技术背景：按下面步骤注册充值、创建令牌，再把接口地址和密钥填进常用客户端，
            即可通过 OpenAI 兼容接口调用模型。
          </p>
        </section>

        {/* 接口地址 */}
        <section className='space-y-4'>
          <SectionHeading
            title='一、接口地址'
            description='下面的地址根据当前访问站点自动生成，可直接复制使用。'
          />
          <EndpointCard origin={origin} />
        </section>

        {/* 三步上手 */}
        <section className='space-y-4'>
          <SectionHeading
            title='二、三步快速上手'
            description='先充值拿到额度，再创建令牌，最后接入客户端。'
          />
          <StepOverview />
        </section>

        {/* 客户端配置 */}
        <section className='space-y-4'>
          <SectionHeading
            title='三、客户端配置指南'
            description='选择你正在使用的客户端，按步骤填写对应字段。'
          />
          <ClientTabs origin={origin} />
        </section>

        {/* SDK 代码示例 */}
        <section className='space-y-4'>
          <SectionHeading
            title='四、程序调用示例'
            description='使用 OpenAI 兼容 SDK 或 curl 直接调用，地址与密钥按下方示例替换。'
          />
          <SdkCodeBlocks origin={origin} />
        </section>

        {/* 模型 ID 指引 */}
        <Card>
          <CardContent className='flex flex-col items-start justify-between gap-4 pt-6 sm:flex-row sm:items-center'>
            <div className='flex items-start gap-3'>
              <span className='bg-primary/10 text-primary flex size-9 shrink-0 items-center justify-center rounded-lg'>
                <Boxes className='size-5' />
              </span>
              <div className='space-y-1'>
                <h3 className='text-sm font-semibold'>模型 ID 在哪里找？</h3>
                <p className='text-muted-foreground/70 text-xs leading-relaxed'>
                  模型广场 /pricing 中每个模型的名称就是调用时的 model
                  参数，区分大小写与空格，建议直接复制，不要手写猜测。
                </p>
              </div>
            </div>
            <Button variant='outline' size='sm' render={<Link to='/pricing' />}>
              查看模型广场
            </Button>
          </CardContent>
        </Card>

        {/* FAQ */}
        <section className='space-y-4'>
          <SectionHeading
            title='五、常见问题'
            description='接入、令牌、额度与流式输出等高频问题。'
          />
          <FaqAccordion />
        </section>
      </div>

      <Footer />
    </PublicLayout>
  )
}

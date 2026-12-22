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
import { KeyRound, Wallet, Plug } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'

const STEPS = [
  {
    icon: Wallet,
    title: '第一步：注册 / 登录并充值',
    description: '未注册先创建账号；登录后前往充值页，使用卡密兑换或在线支付充值额度，额度是调用模型的前提。',
    link: { to: '/wallet', label: '前往充值页' },
  },
  {
    icon: KeyRound,
    title: '第二步：创建 API 令牌',
    description: '进入令牌管理页新建令牌；额度模式可选无限额度或按需设置，分组按自己的需要选择，创建后复制完整 Key。',
    link: { to: '/keys', label: '管理令牌' },
  },
  {
    icon: Plug,
    title: '第三步：复制地址与密钥接入客户端',
    description: '复制下方 Base URL 与令牌，填入客户端的对应字段，选择模型后即可开始对话或程序调用。',
    link: undefined,
  },
]

/** 三步快速上手总览，带充值页 / 令牌页的直达入口。 */
export function StepOverview() {
  return (
    <div className='grid gap-4 md:grid-cols-3'>
      {STEPS.map((step, index) => (
        <Card key={step.title} className='relative'>
          <CardContent className='space-y-3 pt-6'>
            <div className='flex items-center gap-3'>
              <span className='bg-primary/10 text-primary flex size-9 items-center justify-center rounded-lg'>
                <step.icon className='size-5' />
              </span>
              <span className='text-muted-foreground/50 text-xs font-medium'>
                0{index + 1}
              </span>
            </div>
            <h3 className='text-sm font-semibold'>{step.title}</h3>
            <p className='text-muted-foreground/70 text-xs leading-relaxed'>
              {step.description}
            </p>
            {step.link && (
              <Button
                variant='outline'
                size='sm'
                render={<Link to={step.link.to} />}
              >
                {step.link.label}
              </Button>
            )}
          </CardContent>
        </Card>
      ))}
    </div>
  )
}

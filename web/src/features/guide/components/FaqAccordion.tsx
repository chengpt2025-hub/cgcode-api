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
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'

import { FAQS } from '../data'

/** 常见问题手风琴：高频接入与计费问题逐条展开。 */
export function FaqAccordion() {
  return (
    <Accordion className='w-full'>
      {FAQS.map((faq, index) => (
        <AccordionItem
          key={faq.question}
          value={`faq-${index}`}
          className='border-border/60'
        >
          <AccordionTrigger className='text-start hover:no-underline'>
            <span className='pr-3 text-sm font-semibold'>{faq.question}</span>
          </AccordionTrigger>
          <AccordionContent>
            <p className='text-muted-foreground/70 text-sm leading-relaxed'>
              {faq.answer}
            </p>
          </AccordionContent>
        </AccordionItem>
      ))}
    </Accordion>
  )
}

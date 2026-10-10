import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'

import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { symbolDetailPath } from '../paths'
import { SymbolLogo } from './symbol-logo'
import type { MarketSymbol } from '../types'

export function SymbolTable({ symbols }: { symbols: MarketSymbol[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-40">{t('symbols.columns.ticker')}</TableHead>
          <TableHead>{t('symbols.columns.name')}</TableHead>
          <TableHead className="w-28">{t('symbols.columns.exchange')}</TableHead>
          <TableHead className="w-28">{t('symbols.columns.type')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {symbols.map((s) => (
          // Cả dòng bấm được bằng chuột; link ở cột mã cho bàn phím / trình đọc màn hình / mở tab mới
          <TableRow
            key={s.ticker}
            className="cursor-pointer"
            onClick={() => void navigate(symbolDetailPath(s.ticker))}
          >
            <TableCell className="font-semibold">
              <Link
                to={symbolDetailPath(s.ticker)}
                className="hover:text-brand inline-flex items-center gap-2.5"
                onClick={(e) => e.stopPropagation()}
              >
                <SymbolLogo
                  ticker={s.ticker}
                  assetType={s.assetType}
                  exchange={s.exchange}
                  size="sm"
                />
                {s.ticker}
              </Link>
            </TableCell>
            <TableCell className="text-muted-foreground max-w-md truncate">{s.name}</TableCell>
            <TableCell>{s.exchange}</TableCell>
            <TableCell>
              <Badge variant="secondary">{t(`symbols.assetType.${s.assetType}`)}</Badge>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

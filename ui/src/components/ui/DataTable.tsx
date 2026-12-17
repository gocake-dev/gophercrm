import React from 'react';
import { PagingMeta } from '../../api/client';
import { Button } from './Button';

export interface DataTableColumn<T> {
  key: string;
  label: string;
  render?: (item: T, index: number) => React.ReactNode;
}

export interface DataTableProps<T> {
  columns: DataTableColumn<T>[];
  rows: T[];
  getRowKey: (item: T, index: number) => React.Key;
  getRowTestId?: (item: T, index: number) => string | undefined;
  loading?: boolean;
  loadingText?: string;
  emptyText?: string;
  emptyTestId?: string;
  actionsHeader?: string;
  renderActions?: (item: T, index: number) => React.ReactNode;
  paging?: PagingMeta | null;
  page?: number;
  onPageChange?: (nextPage: number) => void;
  tableStyle?: React.CSSProperties;
}

export function DataTable<T>({
  columns,
  rows,
  getRowKey,
  getRowTestId,
  loading = false,
  loadingText = 'Loading...',
  emptyText = 'No records found.',
  emptyTestId,
  actionsHeader = 'Actions',
  renderActions,
  paging,
  page,
  onPageChange,
  tableStyle,
}: DataTableProps<T>) {
  const currentPage = page ?? paging?.page ?? 1;

  if (loading) {
    return <div className="muted">{loadingText}</div>;
  }

  if (rows.length === 0) {
    return (
      <div className="muted" data-testid={emptyTestId}>
        {emptyText}
      </div>
    );
  }

  return (
    <>
      <div className="table-wrap">
        <table style={tableStyle}>
          <thead>
            <tr>
              {columns.map((c) => (
                <th key={c.key}>{c.label}</th>
              ))}
              {renderActions && <th>{actionsHeader}</th>}
            </tr>
          </thead>
          <tbody>
            {rows.map((item, idx) => {
              const rec = item as unknown as Record<string, unknown>;
              return (
                <tr key={getRowKey(item, idx)} data-testid={getRowTestId?.(item, idx)}>
                  {columns.map((c) => (
                    <td key={c.key}>{c.render ? c.render(item, idx) : String(rec[c.key] ?? '')}</td>
                  ))}
                  {renderActions && <td>{renderActions(item, idx)}</td>}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {paging && paging.pageCount > 1 && onPageChange && (
        <div className="space-between" style={{ marginTop: 14 }}>
          <span className="muted">
            Page {paging.page} of {paging.pageCount} ({paging.count} total)
          </span>
          <div className="row">
            <Button size="sm" disabled={currentPage <= 1} onClick={() => onPageChange(currentPage - 1)}>
              Prev
            </Button>
            <Button size="sm" disabled={currentPage >= paging.pageCount} onClick={() => onPageChange(currentPage + 1)}>
              Next
            </Button>
          </div>
        </div>
      )}
    </>
  );
}

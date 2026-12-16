import { fireEvent, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import BasicsTab from '@/pages/xray/basics/BasicsTab';
import type { XraySettingsValue } from '@/hooks/useXraySetting';
import { renderWithProviders } from './test-utils';

describe('BasicsTab reset to default', () => {
  it('requires confirming the reset in a modal before invoking the handler', async () => {
    const onResetDefault = vi.fn();
    renderWithProviders(
      <BasicsTab
        templateSettings={{ log: {} } as unknown as XraySettingsValue}
        setTemplateSettings={vi.fn()}
        outboundTestUrl=""
        onChangeOutboundTestUrl={vi.fn()}
        onResetDefault={onResetDefault}
      />,
    );
    fireEvent.click(screen.getByRole('tab', { name: /Reset to Default/ }));
    fireEvent.click(screen.getByRole('button', { name: /Reset to Default/ }));

    const dialog = await screen.findByRole('dialog');
    expect(dialog.textContent).toContain('Reset to Default');
    expect(onResetDefault).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => expect(onResetDefault).toHaveBeenCalledOnce());
  });
});

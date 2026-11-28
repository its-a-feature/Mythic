import React from 'react';

export function useStoredSplitSizes(storageKey, defaultSizes, minimumPercent = 0) {
    const [sizes, setSizes] = React.useState(() => {
        try {
            const saved = JSON.parse(localStorage.getItem(storageKey));
            if (Array.isArray(saved) && saved.length === 2 &&
                saved.every((size) => Number.isFinite(size) && size > minimumPercent && size < 100 - minimumPercent) &&
                Math.abs(saved[0] + saved[1] - 100) < 0.01) {
                return saved;
            }
        } catch {
            // A blocked or invalid preference should not prevent the pane from rendering.
        }
        return defaultSizes;
    });

    const saveSizes = React.useCallback((nextSizes) => {
        setSizes(nextSizes);
        try {
            localStorage.setItem(storageKey, JSON.stringify(nextSizes));
        } catch {
            // Resizing still works for this visit when browser storage is unavailable.
        }
    }, [storageKey]);

    return [sizes, saveSizes];
}

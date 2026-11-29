import {getGridSelectionState, setGridRowsSelected} from './GridSelection';

test('selecting and clearing filtered rows keeps selections hidden by the filter', () => {
    const rows = Array.from({length: 125}, (_, index) => index + 1);
    const selected = new Set([1, 130]);
    expect(getGridSelectionState(rows, selected)).toEqual({checked: false, indeterminate: true});

    const allMatching = setGridRowsSelected(selected, rows, true);
    expect(allMatching.size).toBe(126);
    expect(allMatching.has(125)).toBe(true);
    expect(getGridSelectionState(rows, allMatching)).toEqual({checked: true, indeterminate: false});
    expect(getGridSelectionState([...rows].reverse(), allMatching)).toEqual({checked: true, indeterminate: false});

    expect(setGridRowsSelected(allMatching, rows, false)).toEqual(new Set([130]));
    expect(selected).toEqual(new Set([1, 130]));
});

test('the header ignores selections outside its rows, including when there are no matches', () => {
    expect(getGridSelectionState([1, 2], new Set([3]))).toEqual({checked: false, indeterminate: false});
    expect(getGridSelectionState([], new Set([3]))).toEqual({checked: false, indeterminate: false});
});

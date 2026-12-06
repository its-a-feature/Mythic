import React from 'react';
import { styled } from '@mui/material/styles';
import {TextField} from '@mui/material';
import {useDebounce} from "../utilities/useDebounce";
const PREFIX = 'MythicTextField';

const classes = {
    root: `${PREFIX}Div-root`,
    textFieldRoot: `${PREFIX}-root`
};

const Root = styled('div')(({theme}) => ({
      [`&.${classes.root}`]: {

      },
}));

const ValidationTextField = styled(TextField)(({theme}) => ({
    [`&.${classes.textFieldRoot}`]: {
        '& .MuiInputBase-root': {
            backgroundColor: theme.palette.background.paper,
            borderRadius: theme.shape.borderRadius,
        },
        '& fieldset': {
            borderColor: theme.borderColor,
            borderWidth: 1,
        },
        '&:hover fieldset': {
            borderColor: theme.palette.text.secondary,
        },
        '& .Mui-focused fieldset': {
            borderColor: `${theme.palette.primary.main} !important`,
            borderWidth: '1px !important',
        },
        '& input:invalid + fieldset': {
            borderColor: theme.palette.error.main,
            borderWidth: 2,
        },
        '& input:valid:focus + fieldset': {
            borderLeftWidth: 2,
            padding: '4px !important', // override inline-style
        },
        '& textarea:focus + textarea + fieldset': {
            borderLeftWidth: 2,
            //padding: '4px !important', // override inline-style
        },
    },
}));

const MythicTextField = ({
                             placeholder,
                             name,
                             validate,
                             width,
                             onChange,
                             requiredValue=false,
                             type = "text",
                             onEnter,
                             autoFocus,
                             autoComplete=false,
                             showLabel = true,
                             variant = "outlined",
                             inline,
                             marginBottom = "5px",
                             value,
                             disabled = false,
                             marginTop = "5px",
                             InputProps = {},
                             inputProps = {},
                             inputLabelProps  = {},
                             multiline = false,
                             maxRows = 10,
                             errorText = "",
                             helperText = "",
                            debounceDelay = 100,
                         }) => {
    const [localValue, setLocalValue] = React.useState({value: value, event: null});
    const [localError, setLocalError] = React.useState(false);
    const debouncedLocalInput = useDebounce(localValue, debounceDelay);
    React.useEffect( () => {
        const error = validate ? validate(debouncedLocalInput.value) : false;
        onChange(name, debouncedLocalInput.value, error, debouncedLocalInput.event);
    }, [debouncedLocalInput]);
    React.useEffect( () => {
        setLocalValue({value: value, event: null});
        setLocalError(previousError => previousError && validate ? validate(value) : false);
        // A new validator alone should leave pending edits intact.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [value]);
    const handleChange = (evt) => {
        const newValue = evt.target.value;
        // Update local state immediately for responsive UI
        setLocalValue({value: newValue, event: evt});
        setLocalError(validate ? validate(newValue) : false);
    };
    const onKeyPress = (event) => {
      if(event.key === "Enter") {
          if(event.shiftKey){
              handleChange(event);
              return;
          }
          if (onEnter !== undefined) {
              event.stopPropagation();
              event.preventDefault();
              onEnter(event);
          }
      }else{
          handleChange(event);
      }
    }
    const resolvedAutoComplete = autoComplete === undefined ? "new-password" : (
        typeof autoComplete === "string" ? autoComplete : (autoComplete ? "on" : "off")
    );

    return (
        <Root style={{width:  width ? width + "rem" : "100%", display: inline ? "inline-block": "",}}>
            <ValidationTextField
                fullWidth={true}
                placeholder={placeholder}
                value={localValue.value}
                onChange={handleChange}
                color={"secondary"}
                onKeyDown={onKeyPress}
                label={showLabel ? name : undefined}
                autoFocus={autoFocus}
                variant={variant}
                data-lpignore={true}
                autoComplete={resolvedAutoComplete}
                disabled={disabled}
                required={requiredValue}
                InputLabelProps={inputLabelProps}
                multiline={multiline}
                maxRows={maxRows}
                error={localError}
                type={type}
                onWheel={ event => event.target.blur() }
                InputProps={{...InputProps, spellCheck: false}}
                inputProps={{...inputProps, autoComplete: resolvedAutoComplete}}
                helperText={localError ? errorText : helperText}
                style={{
                    padding:0,
                    marginBottom: marginBottom ? marginBottom : "5px",
                    marginTop: marginTop ? marginTop: "5px",
                    display: inline ? "inline-block": "",
                }}
                classes={{
                    root: classes.textFieldRoot
                }} />
        </Root>
    );
}
export default MythicTextField;

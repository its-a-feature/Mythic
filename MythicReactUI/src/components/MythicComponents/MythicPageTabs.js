import AppBar from '@mui/material/AppBar';
import Tabs from '@mui/material/Tabs';

export function MythicPageTabs({className = "", ...props}) {
    return (
        <AppBar
            position="static"
            color="default"
            className="mythic-page-tabs-bar no-box-shadow bg-surface-muted border-subtle rounded overflow-hidden"
        >
            <Tabs
                className={`mythic-page-tabs ${className}`}
                variant="scrollable"
                scrollButtons="auto"
                textColor="inherit"
                {...props}
            />
        </AppBar>
    );
}

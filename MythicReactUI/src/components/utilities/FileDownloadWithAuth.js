import {Link} from '@mui/material';
import {MythicActionButton} from "../MythicComponents/MythicActionButton";
import {snackActions} from "./Snackbar";
import {mythicFetch} from "./MythicConnection";

export const handleAuthLink = async (event, href) => {
    event.preventDefault(); // Prevent default anchor link navigation
    try {
        const response = await mythicFetch(href, {
            method: 'GET',
            headers: {
                'Authorization': `Bearer ${localStorage.getItem('access_token')}`,
            },
        });

        if (response.ok) {
            const blob = await response.blob();
            const fileURL = window.URL.createObjectURL(blob);
            const link = document.createElement('a');
            link.href = fileURL;
            const disposition = response.headers.get("content-disposition");
            const encodedFilename = disposition?.match(/^attachment;\s*filename\*=UTF-8''([^;]+)/i)?.[1];
            link.download = encodedFilename
                ? decodeURIComponent(encodedFilename.replaceAll("+", " "))
                : (disposition?.split('filename=')[1] ?? "").replaceAll('"', "");
            document.body.appendChild(link);
            link.click();
            document.body.removeChild(link);
            window.URL.revokeObjectURL(fileURL);
        } else {
            console.error('Authorization failed');
            snackActions.error("Failed to download file");
            console.error(response);
        }
    } catch (error) {
        console.error('Error:', error);
    }
};

export function FileDownloadLinkWithAuth({href, children, ...props}){

    return (
        <Link href={href} onClick={(e) => handleAuthLink(e, href)} {...props}>
            {children}
        </Link>
    );
}

export function FileDownloadButtonWithAuth({href, children, ...props}){

    return (
        <MythicActionButton href={href} onClick={(e) => handleAuthLink(e, href)} {...props}>
            {children}
        </MythicActionButton>
    );
}

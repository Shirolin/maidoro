import React, { useId } from "react";

export interface AccessibleFieldRenderProps {
  id: string;
  descriptionId?: string;
}

export interface AccessibleFieldProps {
  label: string;
  description?: React.ReactNode;
  hideLabel?: boolean;
  className?: string;
  labelWrapperClassName?: string;
  labelClassName?: string;
  descriptionClassName?: string;
  descriptionAs?: "span" | "div";
  children: (props: AccessibleFieldRenderProps) => React.ReactNode;
}

export const AccessibleField: React.FC<AccessibleFieldProps> = ({
  label,
  description,
  hideLabel = false,
  className,
  labelWrapperClassName,
  labelClassName,
  descriptionClassName,
  descriptionAs = "span",
  children,
}) => {
  const id = useId();
  const descriptionId = description ? `${id}-desc` : undefined;

  if (hideLabel) {
    return (
      <>
        <label htmlFor={id} className="sr-only">
          {label}
        </label>
        {children({ id, descriptionId })}
      </>
    );
  }

  const DescTag = descriptionAs;
  const labelNode = (
    <label htmlFor={id} className={labelClassName}>
      {label}
    </label>
  );
  const descNode = description ? (
    <DescTag id={descriptionId} className={descriptionClassName}>
      {description}
    </DescTag>
  ) : null;

  const labelContent =
    labelWrapperClassName !== undefined ? (
      <div className={labelWrapperClassName || undefined}>
        {labelNode}
        {descNode}
      </div>
    ) : (
      <>
        {labelNode}
        {descNode}
      </>
    );

  if (className) {
    return (
      <div className={className}>
        {labelContent}
        {children({ id, descriptionId })}
      </div>
    );
  }

  return (
    <>
      {labelContent}
      {children({ id, descriptionId })}
    </>
  );
};
